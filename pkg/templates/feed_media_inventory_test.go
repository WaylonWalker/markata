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
