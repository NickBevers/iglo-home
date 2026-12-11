package jellyfin

import "testing"

// A listed image with an empty tag still counts as there, as it did before
// the provider seam.
func TestEmptyImageTagsStayListed(t *testing.T) {
	var item Item
	item.ImageTags = map[string]string{"Primary": ""}
	item.BackdropImageTags = []string{""}
	converted := convert(item)
	if !converted.HasArt || !converted.HasBackdrop || converted.Art != "" || converted.Backdrop != "" {
		t.Fatalf("converted %+v", converted)
	}
	if converted := convert(Item{}); converted.HasArt || converted.HasBackdrop {
		t.Fatalf("an item without images %+v", converted)
	}
}
