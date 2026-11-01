package tree

import "testing"

func TestTileDepthGeometry(t *testing.T) {
	for _, c := range []struct {
		depth, width, offset, content int
	}{
		{0, 44, 0, 0},
		{1, 44, 2, 0},
		{5, 44, 8, 2},
		{1, 28, 2, 0},
		{2, 28, 4, 0},
		{3, 28, 4, 2},
		{1, 24, 0, 2},
	} {
		offset, content := tileDepth(c.depth, c.width)
		if offset != c.offset || content != c.content {
			t.Fatalf("tileDepth(%d, %d) = %d, %d; want %d, %d",
				c.depth, c.width, offset, content, c.offset, c.content)
		}
		if offset%2 != 0 {
			t.Fatalf("tileDepth(%d, %d) offset = %d, want an even step", c.depth, c.width, offset)
		}
	}

	if !tileMarkFits(24, 5) {
		t.Fatal("a 24-cell tile cannot carry TSK-1 and its claim mark")
	}
	if tileMarkFits(23, 5) {
		t.Fatal("a 23-cell tile claims room for TSK-1 and its claim mark")
	}
	if tileMarkFits(24, 6) {
		t.Fatal("a 24-cell tile claims room for a six-cell ID and its claim mark")
	}
}
