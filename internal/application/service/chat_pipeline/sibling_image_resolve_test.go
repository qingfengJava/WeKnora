package chatpipeline

import (
	"context"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

// siblingKnowledgeRepoStub 只实现懒关联用到的两个查询，其余方法继承空接口。
type siblingKnowledgeRepoStub struct {
	interfaces.KnowledgeRepository
	rows []*types.Knowledge
}

func (s *siblingKnowledgeRepoStub) GetKnowledgeBatchByIDOnly(_ context.Context, ids []string) ([]*types.Knowledge, error) {
	var out []*types.Knowledge
	for _, row := range s.rows {
		for _, id := range ids {
			if row.ID == id {
				out = append(out, row)
			}
		}
	}
	return out, nil
}

func (s *siblingKnowledgeRepoStub) ListPagedKnowledgeByKnowledgeBaseID(
	_ context.Context, _ uint64, kbID string, _ *types.Pagination, filter types.KnowledgeListFilter,
) ([]*types.Knowledge, int64, error) {
	var matched []*types.Knowledge
	for _, row := range s.rows {
		if row.KnowledgeBaseID == kbID && row.FolderPath == filter.FolderPath {
			matched = append(matched, row)
		}
	}
	return matched, int64(len(matched)), nil
}

// siblingChunkRepoStub 只提供兄弟图父分片，子分片证据查询返回空。
type siblingChunkRepoStub struct {
	interfaces.ChunkRepository
	chunks map[string][]*types.Chunk
}

func (s *siblingChunkRepoStub) ListChunksByKnowledgeID(_ context.Context, _ uint64, knowledgeID string) ([]*types.Chunk, error) {
	return s.chunks[knowledgeID], nil
}

func (s *siblingChunkRepoStub) ListChunksByParentIDsOnly(_ context.Context, _ []string) ([]*types.Chunk, error) {
	return nil, nil
}

const siblingTestInfoJSON = `[{"url":"local://files/1/image_4.png","caption":"加锁方案对比表"}]`

func newSiblingTestPlugin(rows []*types.Knowledge, chunks map[string][]*types.Chunk) *PluginIntoChatMessage {
	return &PluginIntoChatMessage{
		knowledgeRepo: &siblingKnowledgeRepoStub{rows: rows},
		chunkRepo:     &siblingChunkRepoStub{chunks: chunks},
	}
}

func siblingTestSource(folder string) *types.Knowledge {
	return &types.Knowledge{ID: "doc1", TenantID: 1, KnowledgeBaseID: "kb1", FileName: "11.md", FolderPath: folder, FileType: "md"}
}

func siblingTestImage(folder, name string) *types.Knowledge {
	return &types.Knowledge{ID: "img1", TenantID: 1, KnowledgeBaseID: "kb1", FileName: name, FolderPath: folder, FileType: "png"}
}

func siblingTestChunks() map[string][]*types.Chunk {
	return map[string][]*types.Chunk{
		"img1": {{ID: "c1", ImageInfo: siblingTestInfoJSON}},
	}
}

// 同目录命中：相对链接被替换为存储地址，图片信息合并，增强后描述随原位置注入。
func TestSiblingImageResolveSameFolder(t *testing.T) {
	plugin := newSiblingTestPlugin(
		[]*types.Knowledge{siblingTestSource("redis"), siblingTestImage("redis", "image_4.png")},
		siblingTestChunks(),
	)
	result := &types.SearchResult{
		ID: "chunk1", KnowledgeID: "doc1", KnowledgeBaseID: "kb1",
		Content: "方案如下：\n![图4](image_4.png)\n以上。",
	}
	plugin.resolveSiblingRelativeImages(context.Background(), []*types.SearchResult{result})

	if !strings.Contains(result.Content, "![图4](local://files/1/image_4.png)") {
		t.Fatalf("relative link not rewritten: %q", result.Content)
	}
	if !strings.Contains(result.ImageInfo, "加锁方案对比表") {
		t.Fatalf("sibling image info not merged: %q", result.ImageInfo)
	}
	passage := getEnrichedPassageForChat(context.Background(), result)
	if !strings.Contains(passage, "加锁方案对比表") || !strings.Contains(passage, "local://files/1/image_4.png") {
		t.Fatalf("enriched passage lost image or caption: %q", passage)
	}
}

// 跨目录不命中：同名文件在别的目录时保持原样。
func TestSiblingImageResolveCrossFolderMisses(t *testing.T) {
	plugin := newSiblingTestPlugin(
		[]*types.Knowledge{siblingTestSource("redis"), siblingTestImage("other", "image_4.png")},
		siblingTestChunks(),
	)
	result := &types.SearchResult{ID: "chunk1", KnowledgeID: "doc1", KnowledgeBaseID: "kb1", Content: "![图4](image_4.png)"}
	plugin.resolveSiblingRelativeImages(context.Background(), []*types.SearchResult{result})
	if result.Content != "![图4](image_4.png)" || result.ImageInfo != "" {
		t.Fatalf("cross-folder sibling must not bind: %q / %q", result.Content, result.ImageInfo)
	}
}

// 越界保护：从根目录用 ../ 越出知识库时不匹配。
func TestSiblingImageResolveEscapeRejected(t *testing.T) {
	plugin := newSiblingTestPlugin(
		[]*types.Knowledge{siblingTestSource(""), siblingTestImage("", "image_4.png")},
		siblingTestChunks(),
	)
	result := &types.SearchResult{ID: "chunk1", KnowledgeID: "doc1", KnowledgeBaseID: "kb1", Content: "![图4](../image_4.png)"}
	plugin.resolveSiblingRelativeImages(context.Background(), []*types.SearchResult{result})
	if result.Content != "![图4](../image_4.png)" {
		t.Fatalf("escaping href must stay untouched: %q", result.Content)
	}
}

// 无兄弟图降级：查不到同名图片知识时保持原样，不阻塞。
func TestSiblingImageResolveNoSiblingDegrades(t *testing.T) {
	plugin := newSiblingTestPlugin([]*types.Knowledge{siblingTestSource("redis")}, nil)
	result := &types.SearchResult{ID: "chunk1", KnowledgeID: "doc1", KnowledgeBaseID: "kb1", Content: "![图4](image_4.png)"}
	plugin.resolveSiblingRelativeImages(context.Background(), []*types.SearchResult{result})
	if result.Content != "![图4](image_4.png)" || result.ImageInfo != "" {
		t.Fatalf("missing sibling must degrade silently: %q / %q", result.Content, result.ImageInfo)
	}
}

// 绝对链接不动：http 链接不触发解析。
func TestSiblingImageResolveAbsoluteUntouched(t *testing.T) {
	plugin := newSiblingTestPlugin(
		[]*types.Knowledge{siblingTestSource("redis"), siblingTestImage("redis", "image_4.png")},
		siblingTestChunks(),
	)
	original := "![图4](https://example.com/image_4.png)"
	result := &types.SearchResult{ID: "chunk1", KnowledgeID: "doc1", KnowledgeBaseID: "kb1", Content: original}
	plugin.resolveSiblingRelativeImages(context.Background(), []*types.SearchResult{result})
	if result.Content != original || result.ImageInfo != "" {
		t.Fatalf("absolute URL must stay untouched: %q / %q", result.Content, result.ImageInfo)
	}
}

// 子目录命中：相对路径带子目录时按拼接后的精确目录匹配。
func TestSiblingImageResolveSubFolder(t *testing.T) {
	plugin := newSiblingTestPlugin(
		[]*types.Knowledge{siblingTestSource("a/b"), siblingTestImage("a/b/img", "c.png")},
		map[string][]*types.Chunk{"img1": {{ID: "c1", ImageInfo: siblingTestInfoJSON}}},
	)
	result := &types.SearchResult{ID: "chunk1", KnowledgeID: "doc1", KnowledgeBaseID: "kb1", Content: "![c](img/c.png)"}
	plugin.resolveSiblingRelativeImages(context.Background(), []*types.SearchResult{result})
	if !strings.Contains(result.Content, "local://files/1/image_4.png") {
		t.Fatalf("sub-folder sibling not bound: %q", result.Content)
	}
}

// 已有图片信息保留：合并时不丢原有 entry。
func TestSiblingImageResolveKeepsExistingInfo(t *testing.T) {
	plugin := newSiblingTestPlugin(
		[]*types.Knowledge{siblingTestSource("redis"), siblingTestImage("redis", "image_4.png")},
		siblingTestChunks(),
	)
	result := &types.SearchResult{
		ID: "chunk1", KnowledgeID: "doc1", KnowledgeBaseID: "kb1",
		Content:   "![图4](image_4.png)",
		ImageInfo: `[{"url":"local://other.png","caption":"原有描述"}]`,
	}
	plugin.resolveSiblingRelativeImages(context.Background(), []*types.SearchResult{result})
	if !strings.Contains(result.ImageInfo, "原有描述") || !strings.Contains(result.ImageInfo, "加锁方案对比表") {
		t.Fatalf("existing image info must survive merge: %q", result.ImageInfo)
	}
}