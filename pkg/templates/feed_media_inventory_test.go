package templates

import (
	"testing"

	"github.com/WaylonWalker/markata/pkg/models"
)

func TestFeedMediaInventoryTotal(t *testing.T) {
	post := &models.Post{
		ArticleHTML: `<img src="one.png"><img src="one.png"><video src="clip.mp4"></video><a href="part.stl">model</a><model-viewer src="part.stl"></model-viewer>`,
		Extra: map[string]interface{}{
			inventoryImageField: "one.png",
			"gallery": []map[string]interface{}{
				{inventorySource: "one.png"},
				{inventorySource: "two.png"},
			},
		},
	}
	got := feedMediaInventory(post)
	if got.Total != 5 || len(got.Rows) != 4 || got.Rows[0].Count != 2 {
		t.Fatalf("unexpected inventory: %+v", got)
	}
	if empty := feedMediaInventory(&models.Post{ArticleHTML: "<p>part.stl</p>"}); empty.Total != 0 {
		t.Fatalf("plain text must not count as media: %+v", empty)
	}
}

func TestFeedMediaInventoryEmbedCards(t *testing.T) {
	linkCard := `<div class="embed-card embed-card-external" data-markata-embed="true">
  <a href="https://example.com/article" class="embed-card-link" target="_blank" rel="noopener noreferrer">
    <div class="embed-card-image"><img src="https://example.com/og.png" alt="" loading="lazy"></div>
    <div class="embed-card-content"><div class="embed-card-title">Article</div></div>
  </a>
</div>`
	richCard := `<div class="embed-card embed-card-external" data-markata-embed="true">
  <div class="embed-card-rich"><iframe src="https://player.example.com/1"></iframe></div>
</div>`
	got := feedMediaInventory(&models.Post{ArticleHTML: `<p>text</p>` + linkCard + richCard + `<img src="own.png">`})
	want := map[string]int{inventoryImages: 1, inventoryEmbeds: 2}
	if got.Total != 3 || len(got.Rows) != len(want) {
		t.Fatalf("unexpected inventory: %+v", got)
	}
	for _, row := range got.Rows {
		if row.Count != want[row.Kind] {
			t.Errorf("%s = %d, want %d", row.Kind, row.Count, want[row.Kind])
		}
	}
}
