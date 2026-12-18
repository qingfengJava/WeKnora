package chatpipeline

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/Tencent/WeKnora/internal/infrastructure/docparser"
	"github.com/Tencent/WeKnora/internal/searchutil"
	"github.com/Tencent/WeKnora/internal/types"
)

// 单个目录最多翻多少页兄弟知识，与预览端上限一致，避免超大目录拖慢问答。
const siblingImagePageLimit = 20

// 兄弟知识列表每页条数。
const siblingImagePageSize = 100

// imageHrefSpan 定位分片正文中一个 Markdown 图片链接的目标区间。
type imageHrefSpan struct {
	href  string
	start int
	end   int
}

// resolvedImageSpan 记录一个已关联到兄弟图片知识的链接及其存储地址。
type resolvedImageSpan struct {
	span  imageHrefSpan
	url   string
	infos []types.ImageInfo
}

// resolveSiblingRelativeImages 在检索组装阶段把分片中的相对图片链接
// 关联到同知识库同目录的兄弟图片知识（懒关联）。
// 入库时相对链接没有图片字节会被原样保留，这里按「同目录 + 同名」补齐
// 存储地址与图片信息，使模型上下文保留原文图文位置且图片可渲染。
// 任何一步失败都保持原样降级，不阻塞回答。
func (p *PluginIntoChatMessage) resolveSiblingRelativeImages(ctx context.Context, results []*types.SearchResult) {
	if p.knowledgeRepo == nil || p.chunkRepo == nil {
		return
	}

	type pendingPassage struct {
		result *types.SearchResult
		spans  []imageHrefSpan
	}
	var pending []pendingPassage
	idSet := make(map[string]bool)
	for _, result := range results {
		if result == nil || result.KnowledgeID == "" {
			continue
		}
		spans := relativeImageSpans(result.Content)
		if len(spans) == 0 {
			continue
		}
		pending = append(pending, pendingPassage{result: result, spans: spans})
		idSet[result.KnowledgeID] = true
	}
	if len(pending) == 0 {
		return
	}

	ids := make([]string, 0, len(idSet))
	for id := range idSet {
		ids = append(ids, id)
	}
	sources, err := p.knowledgeRepo.GetKnowledgeBatchByIDOnly(ctx, ids)
	if err != nil {
		pipelineWarn(ctx, "IntoChatMessage", "sibling_image_source_lookup_failed", map[string]interface{}{
			"error": err.Error(),
		})
		return
	}
	sourceMap := make(map[string]*types.Knowledge, len(sources))
	for _, knowledge := range sources {
		if knowledge != nil {
			sourceMap[knowledge.ID] = knowledge
		}
	}

	// 请求内缓存：同目录兄弟列表与同图片的图片信息只查一次。
	folderCache := make(map[string][]*types.Knowledge)
	infoCache := make(map[string][]types.ImageInfo)
	for _, item := range pending {
		source := sourceMap[item.result.KnowledgeID]
		if source == nil {
			continue
		}
		p.bindPassageSiblingImages(ctx, item.result, item.spans, source, folderCache, infoCache)
	}
}

// relativeImageSpans 只挑知识相对链接（裸文件名、./、../），
// 绝对 URL、站内根路径、data URI 一律不动。
func relativeImageSpans(content string) []imageHrefSpan {
	if content == "" {
		return nil
	}
	var spans []imageHrefSpan
	for _, loc := range searchutil.MarkdownImageRegex.FindAllStringSubmatchIndex(content, -1) {
		start, end := loc[4], loc[5]
		href := strings.TrimSpace(content[start:end])
		if href == "" || strings.Contains(href, "://") || strings.HasPrefix(href, "/") || strings.HasPrefix(href, "data:") {
			continue
		}
		// 带标题或引号的复杂目标保守跳过，避免误改写。
		if strings.ContainsAny(href, " \t\"'") {
			continue
		}
		spans = append(spans, imageHrefSpan{href: href, start: start, end: end})
	}
	return spans
}

// siblingImageLocation 按源文档目录解析相对链接，语义与预览端一致：
// 精确目录 + 文件名，`..` 越出知识库根目录时不匹配。
func siblingImageLocation(sourceFolder, href string) (folder, name string, ok bool) {
	decoded, err := url.PathUnescape(href)
	if err != nil || decoded == "" {
		return "", "", false
	}
	segments := make([]string, 0)
	for _, part := range strings.Split(strings.ReplaceAll(sourceFolder, "\\", "/"), "/") {
		if part != "" && part != "." {
			segments = append(segments, part)
		}
	}
	parts := strings.Split(strings.ReplaceAll(decoded, "\\", "/"), "/")
	for i, part := range parts {
		last := i == len(parts)-1
		switch {
		case part == "" || part == ".":
			if last {
				return "", "", false
			}
		case part == "..":
			if last || len(segments) == 0 {
				return "", "", false
			}
			segments = segments[:len(segments)-1]
		default:
			if last {
				name = strings.TrimSpace(part)
				if name == "" || name == "." || name == ".." {
					return "", "", false
				}
				return strings.Join(segments, "/"), name, true
			}
			segments = append(segments, part)
		}
	}
	return "", "", false
}

// bindPassageSiblingImages 把单个分片的相对链接替换为兄弟图存储地址，
// 并合并图片信息供现有「原位置保持」增强机制注入描述/识别文字。
func (p *PluginIntoChatMessage) bindPassageSiblingImages(
	ctx context.Context,
	result *types.SearchResult,
	spans []imageHrefSpan,
	source *types.Knowledge,
	folderCache map[string][]*types.Knowledge,
	infoCache map[string][]types.ImageInfo,
) {
	var resolved []resolvedImageSpan
	for _, span := range spans {
		folder, name, ok := siblingImageLocation(source.FolderPath, span.href)
		if !ok {
			continue
		}
		var sibling *types.Knowledge
		for _, knowledge := range p.listFolderKnowledge(ctx, source, folder, folderCache) {
			if knowledge != nil && knowledge.ID != source.ID && knowledge.FileName == name && docparser.IsImageFormat(knowledge.FileType) {
				sibling = knowledge
				break
			}
		}
		if sibling == nil {
			continue
		}
		infos := p.siblingImageInfos(ctx, sibling, infoCache)
		if len(infos) == 0 {
			continue
		}
		imageURL := infos[0].URL
		if imageURL == "" {
			imageURL = infos[0].OriginalURL
		}
		if imageURL == "" {
			continue
		}
		resolved = append(resolved, resolvedImageSpan{span: span, url: imageURL, infos: infos})
	}
	if len(resolved) == 0 {
		return
	}

	// 从右往左替换，保持其余链接区间不位移。
	content := result.Content
	for i := len(resolved) - 1; i >= 0; i-- {
		item := resolved[i]
		content = content[:item.span.start] + item.url + content[item.span.end:]
	}
	result.Content = content

	var merged []types.ImageInfo
	if result.ImageInfo != "" {
		_ = json.Unmarshal([]byte(result.ImageInfo), &merged)
	}
	present := make(map[string]bool)
	for _, info := range merged {
		if info.URL != "" {
			present[info.URL] = true
		}
		if info.OriginalURL != "" {
			present[info.OriginalURL] = true
		}
	}
	for _, item := range resolved {
		for _, info := range item.infos {
			if info.URL != "" && !present[info.URL] {
				merged = append(merged, info)
				present[info.URL] = true
			}
		}
	}
	if data, err := json.Marshal(merged); err == nil {
		result.ImageInfo = string(data)
	}
}

// listFolderKnowledge 按「知识库 + 精确目录」翻页取兄弟知识，请求内缓存。
func (p *PluginIntoChatMessage) listFolderKnowledge(
	ctx context.Context,
	source *types.Knowledge,
	folder string,
	folderCache map[string][]*types.Knowledge,
) []*types.Knowledge {
	key := source.KnowledgeBaseID + "|" + folder
	if cached, ok := folderCache[key]; ok {
		return cached
	}
	var all []*types.Knowledge
	for page := 1; page <= siblingImagePageLimit; page++ {
		rows, total, err := p.knowledgeRepo.ListPagedKnowledgeByKnowledgeBaseID(
			ctx, source.TenantID, source.KnowledgeBaseID,
			&types.Pagination{Page: page, PageSize: siblingImagePageSize},
			types.KnowledgeListFilter{FolderPath: folder, FolderScope: types.FolderScopeExact},
		)
		if err != nil {
			pipelineWarn(ctx, "IntoChatMessage", "sibling_image_folder_lookup_failed", map[string]interface{}{
				"knowledge_base_id": source.KnowledgeBaseID,
				"folder_path":       folder,
				"error":             err.Error(),
			})
			folderCache[key] = nil
			return nil
		}
		all = append(all, rows...)
		if len(rows) == 0 || int64(len(all)) >= total {
			break
		}
	}
	folderCache[key] = all
	return all
}

// siblingImageInfos 取兄弟图片知识的图片信息（存储地址 + 描述/识别文字），
// 复用现有子分片证据合并机制，请求内缓存。
func (p *PluginIntoChatMessage) siblingImageInfos(
	ctx context.Context,
	sibling *types.Knowledge,
	infoCache map[string][]types.ImageInfo,
) []types.ImageInfo {
	if cached, ok := infoCache[sibling.ID]; ok {
		return cached
	}
	chunks, err := p.chunkRepo.ListChunksByKnowledgeID(ctx, sibling.TenantID, sibling.ID)
	if err != nil || len(chunks) == 0 {
		infoCache[sibling.ID] = nil
		return nil
	}
	pseudo := make([]*types.SearchResult, 0, len(chunks))
	for _, chunk := range chunks {
		if chunk != nil {
			pseudo = append(pseudo, &types.SearchResult{ID: chunk.ID, ImageInfo: chunk.ImageInfo})
		}
	}
	searchutil.EnrichSearchResultsImageInfoOnly(ctx, p.chunkRepo, pseudo)
	var infos []types.ImageInfo
	for _, item := range pseudo {
		if item.ImageInfo == "" {
			continue
		}
		var entries []types.ImageInfo
		if json.Unmarshal([]byte(item.ImageInfo), &entries) != nil {
			continue
		}
		for _, entry := range entries {
			if entry.URL != "" || entry.OriginalURL != "" {
				infos = append(infos, entry)
			}
		}
	}
	infoCache[sibling.ID] = infos
	return infos
}