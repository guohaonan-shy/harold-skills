package spec

import (
	"bytes"
	"reflect"
	"testing"
)

func TestIsBinaryDetectsNulInFirst8000Bytes(t *testing.T) {
	if IsBinary([]byte("plain text\n<<<<<<< HEAD\n")) {
		t.Fatal("plain text should not be binary")
	}
	if !IsBinary([]byte("png\x00data")) {
		t.Fatal("data with NUL in first 8000 bytes should be binary")
	}
	tail := append(bytes.Repeat([]byte("a"), 8000), 0)
	if IsBinary(tail) {
		t.Fatal("NUL after byte 8000 should not be treated as binary")
	}
}

func TestConflictMarkerLines(t *testing.T) {
	cases := []struct {
		name     string
		text     string
		markdown bool
		want     []int
	}{
		{
			name: "standard markers",
			text: "ok\n<<<<<<< HEAD\nleft\n=======\nright\n>>>>>>> main\n",
			want: []int{2, 4, 6},
		},
		{
			name: "diff3 ancestor marker",
			text: "<<<<<<< HEAD\nleft\n||||||| base\nbase\n=======\nright\n>>>>>>> branch\n",
			want: []int{1, 3, 5, 7},
		},
		{
			name: "orphan start and end markers",
			text: "<<<<<<< HEAD\nmiddle\n=======\nafter\n>>>>>>> other\n>>>>>>> stray\n",
			want: []int{1, 3, 5, 6},
		},
		{
			name: "crlf line endings",
			text: "ok\r\n<<<<<<< HEAD\r\n=======\r\n>>>>>>> main\r\n",
			want: []int{2, 3, 4},
		},
		{
			name:     "markdown fenced code blocks are ignored",
			markdown: true,
			text:     "```md\n<<<<<<< HEAD\n=======\n>>>>>>> main\n```\n  ~~~text\n||||||| base\n  ~~~\nreal\n<<<<<<< HEAD\n",
			want:     []int{10},
		},
		{
			name:     "longer backtick fence ignores shorter closing ticks",
			markdown: true,
			text:     "````md\n```\n<<<<<<< HEAD\n=======\n>>>>>>> main\n```\n````\n",
			want:     nil,
		},
		{
			name:     "non-markdown scans inside backticks",
			markdown: false,
			text:     "```\n<<<<<<< HEAD\n```\n",
			want:     []int{2},
		},
		{
			name:     "markdown setext h1 underline is ignored outside conflict",
			markdown: true,
			text:     "Heading\n=======\n\nBody\n",
			want:     nil,
		},
		{
			name:     "leading triple-backtick inline code does not open a fence",
			markdown: true,
			text:     "```git status``` 显示当前状态。\n\n<<<<<<< HEAD\nleft\n=======\nright\n>>>>>>> main\n",
			want:     []int{3, 5, 7},
		},
		{
			name:     "backtick line with backtick in info string does not open a fence",
			markdown: true,
			text:     "```foo`bar\n<<<<<<< HEAD\n",
			want:     []int{2},
		},
		{
			name:     "four-space or tab indented ticks are not code fences",
			markdown: true,
			text:     "    ```\n<<<<<<< HEAD\n\t~~~\n>>>>>>> main\n",
			want:     []int{2, 4},
		},
		{
			name:     "three-space indented fence opens and closes properly",
			markdown: true,
			text:     "   ```md\n<<<<<<< HEAD\n   ```  \t\n>>>>>>> main\n",
			want:     []int{4},
		},
		{
			name:     "four-space, tab, and trailing-text lines do not close a fence",
			markdown: true,
			text:     "```md\n    ```\n\t```\n```info\n<<<<<<< HEAD\n```\n>>>>>>> main\n",
			want:     []int{7},
		},
		{
			name:     "four-space indented closing fence leaves fence open",
			markdown: true,
			text:     "```md\n    ```\n<<<<<<< HEAD\n```\n>>>>>>> main\n",
			want:     []int{5},
		},
		{
			name:     "tilde fence allows backticks and tildes in info string",
			markdown: true,
			text:     "~~~`info`~~~\n<<<<<<< HEAD\n~~~\n>>>>>>> main\n",
			want:     []int{4},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ConflictMarkerLines(tc.text, tc.markdown)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFormatConflictLines(t *testing.T) {
	if got, want := FormatConflictLines([]int{2, 4, 6}), "2、4、6"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
