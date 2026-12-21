package research

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

const freeSocialProvider = "sft"

// StripYouTubeTranscriptSegments removes the per-sentence "segments" field from a Monid
// YouTube transcript response (inside "output", or at the top level if unwrapped) and sets
// "segmentsOmitted": true. Responses without a "segments" field are returned unchanged.
func StripYouTubeTranscriptSegments(raw []byte) []byte {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil || top == nil {
		return raw
	}
	if outRaw, ok := top["output"]; ok {
		var outObj map[string]json.RawMessage
		if err := json.Unmarshal(outRaw, &outObj); err == nil && outObj != nil {
			if _, hasSegments := outObj["segments"]; hasSegments {
				delete(outObj, "segments")
				outObj["segmentsOmitted"] = json.RawMessage("true")
				reencodedOut, err := json.Marshal(outObj)
				if err != nil {
					return raw
				}
				top["output"] = reencodedOut
				reencodedTop, err := json.Marshal(top)
				if err != nil {
					return raw
				}
				return reencodedTop
			}
			return raw
		}
	}
	if _, hasSegments := top["segments"]; hasSegments {
		delete(top, "segments")
		top["segmentsOmitted"] = json.RawMessage("true")
		reencodedTop, err := json.Marshal(top)
		if err != nil {
			return raw
		}
		return reencodedTop
	}
	return raw
}

func isHTTPURL(s string) bool {
	trimmed := strings.TrimSpace(s)
	return strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://")
}

func normalizeSubreddit(name string) string {
	s := strings.TrimSpace(name)
	s = strings.TrimPrefix(s, "/")
	if len(s) >= 2 && (s[0] == 'r' || s[0] == 'R') && s[1] == '/' {
		s = s[2:]
	}
	return strings.Trim(s, "/")
}

func addOutputFlag(cmd *cobra.Command) {
	cmd.Flags().StringP("output", "o", "", "将完整结果写入指定文件，标准输出仅打印路径与字节数摘要")
}

func (d Deps) runFreeSocial(cmd *cobra.Command, endpoint string, input map[string]any, transform func([]byte) []byte) error {
	timeout, _ := cmd.Flags().GetDuration("timeout")
	outputPath, _ := cmd.Flags().GetString("output")

	inputJSON, err := json.Marshal(input)
	if err != nil {
		return fmt.Errorf("编码请求输入失败：%w", err)
	}
	client, err := d.newClient(timeout)
	if err != nil {
		return err
	}
	raw, err := client.RunTrustedFree(context.Background(), freeSocialProvider, endpoint, inputJSON)
	if err != nil {
		return err
	}
	if transform != nil {
		raw = transform(raw)
	}
	return WriteOutput(d.out(), raw, outputPath)
}

func youtubeCommand(d Deps) *cobra.Command {
	group := registry.Group("youtube", "YouTube 免费社媒数据采样（固定走 Monid sft /free/youtube/*）")

	search := &cobra.Command{
		Use:           "search <query>",
		Short:         "免费检索 YouTube 视频（sft /free/youtube/search）",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			limit, _ := cmd.Flags().GetInt("limit")
			input := map[string]any{"query": args[0]}
			if limit > 0 {
				input["limit"] = limit
			}
			return d.runFreeSocial(cmd, "/free/youtube/search", input, nil)
		},
	}
	search.Flags().Int("limit", 0, "最多返回的视频条数")
	addOutputFlag(search)
	registry.Mark(search, registry.CallerSession, "")

	transcript := &cobra.Command{
		Use:           "transcript <video-url-or-id>",
		Short:         "免费抓取 YouTube 视频字幕（默认剥离 segments 时间戳，--with-segments 保留）",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			lang, _ := cmd.Flags().GetString("lang")
			withSegments, _ := cmd.Flags().GetBool("with-segments")
			input := map[string]any{}
			if isHTTPURL(args[0]) {
				input["url"] = args[0]
			} else {
				input["videoId"] = args[0]
			}
			if strings.TrimSpace(lang) != "" {
				input["lang"] = strings.TrimSpace(lang)
			}
			var transform func([]byte) []byte
			if !withSegments {
				transform = StripYouTubeTranscriptSegments
			}
			return d.runFreeSocial(cmd, "/free/youtube/transcript", input, transform)
		},
	}
	transcript.Flags().String("lang", "", "优先抓取的字幕语言代码（如 en）")
	transcript.Flags().Bool("with-segments", false, "保留原始逐句时间戳 segments 数组（默认剥离以节省上下文）")
	addOutputFlag(transcript)
	registry.Mark(transcript, registry.CallerSession, "")

	comments := &cobra.Command{
		Use:           "comments <video-url-or-id>",
		Short:         "免费抓取 YouTube 视频评论（sft /free/youtube/comments）",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			limit, _ := cmd.Flags().GetInt("limit")
			input := map[string]any{}
			if isHTTPURL(args[0]) {
				input["url"] = args[0]
			} else {
				input["videoId"] = args[0]
			}
			if limit > 0 {
				input["limit"] = limit
			}
			return d.runFreeSocial(cmd, "/free/youtube/comments", input, nil)
		},
	}
	comments.Flags().Int("limit", 0, "最多返回的评论条数")
	addOutputFlag(comments)
	registry.Mark(comments, registry.CallerSession, "")

	video := &cobra.Command{
		Use:           "video <video-url-or-id>",
		Short:         "免费获取 YouTube 视频详情（sft /free/youtube/video）",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			input := map[string]any{}
			if isHTTPURL(args[0]) {
				input["url"] = args[0]
			} else {
				input["videoId"] = args[0]
			}
			return d.runFreeSocial(cmd, "/free/youtube/video", input, nil)
		},
	}
	addOutputFlag(video)
	registry.Mark(video, registry.CallerSession, "")

	group.AddCommand(search, transcript, comments, video)
	return group
}

func redditCommand(d Deps) *cobra.Command {
	group := registry.Group("reddit", "Reddit 免费社媒数据采样（固定走 Monid sft /free/reddit/*）")

	search := &cobra.Command{
		Use:           "search <query>",
		Short:         "免费检索 Reddit 帖子（sft /free/reddit/search）",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			subreddit, _ := cmd.Flags().GetString("subreddit")
			sort, _ := cmd.Flags().GetString("sort")
			timeWindow, _ := cmd.Flags().GetString("time")
			limit, _ := cmd.Flags().GetInt("limit")

			input := map[string]any{"query": args[0]}
			if sub := normalizeSubreddit(subreddit); sub != "" {
				input["subreddit"] = sub
			}
			if s := strings.TrimSpace(sort); s != "" {
				input["sort"] = s
			}
			if tw := strings.TrimSpace(timeWindow); tw != "" {
				input["time"] = tw
			}
			if limit > 0 {
				input["limit"] = limit
			}
			return d.runFreeSocial(cmd, "/free/reddit/search", input, nil)
		},
	}
	search.Flags().String("subreddit", "", "限定检索的 subreddit 名称（如 macapps 或 r/macapps）")
	search.Flags().String("sort", "", "排序方式（如 relevance、hot、top、new、comments）")
	search.Flags().String("time", "", "时间窗（如 hour、day、week、month、year、all）")
	search.Flags().Int("limit", 0, "最多返回的帖子条数")
	addOutputFlag(search)
	registry.Mark(search, registry.CallerSession, "")

	comments := &cobra.Command{
		Use:           "comments <post-url-or-id>",
		Short:         "免费抓取 Reddit 帖子评论（sft /free/reddit/comments）",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sort, _ := cmd.Flags().GetString("sort")
			limit, _ := cmd.Flags().GetInt("limit")

			input := map[string]any{}
			if isHTTPURL(args[0]) {
				input["url"] = args[0]
			} else {
				input["postId"] = args[0]
			}
			if s := strings.TrimSpace(sort); s != "" {
				input["sort"] = s
			}
			if limit > 0 {
				input["limit"] = limit
			}
			return d.runFreeSocial(cmd, "/free/reddit/comments", input, nil)
		},
	}
	comments.Flags().String("sort", "", "评论排序方式（如 best、top、new、controversial）")
	comments.Flags().Int("limit", 0, "最多返回的评论条数")
	addOutputFlag(comments)
	registry.Mark(comments, registry.CallerSession, "")

	post := &cobra.Command{
		Use:           "post <post-url-or-id>",
		Short:         "免费获取 Reddit 帖子详情（sft /free/reddit/post）",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			input := map[string]any{}
			if isHTTPURL(args[0]) {
				input["url"] = args[0]
			} else {
				input["postId"] = args[0]
			}
			return d.runFreeSocial(cmd, "/free/reddit/post", input, nil)
		},
	}
	addOutputFlag(post)
	registry.Mark(post, registry.CallerSession, "")

	subreddit := &cobra.Command{
		Use:           "subreddit <name>",
		Short:         "免费获取指定 subreddit 帖子列表（sft /free/reddit/subreddit-posts）",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sort, _ := cmd.Flags().GetString("sort")
			timeWindow, _ := cmd.Flags().GetString("time")
			limit, _ := cmd.Flags().GetInt("limit")

			input := map[string]any{"subreddit": normalizeSubreddit(args[0])}
			if s := strings.TrimSpace(sort); s != "" {
				input["sort"] = s
			}
			if tw := strings.TrimSpace(timeWindow); tw != "" {
				input["time"] = tw
			}
			if limit > 0 {
				input["limit"] = limit
			}
			return d.runFreeSocial(cmd, "/free/reddit/subreddit-posts", input, nil)
		},
	}
	subreddit.Flags().String("sort", "", "排序方式（如 hot、new、top、rising）")
	subreddit.Flags().String("time", "", "时间窗（如 hour、day、week、month、year、all）")
	subreddit.Flags().Int("limit", 0, "最多返回的帖子条数")
	addOutputFlag(subreddit)
	registry.Mark(subreddit, registry.CallerSession, "")

	group.AddCommand(search, comments, post, subreddit)
	return group
}

func xCommand(d Deps) *cobra.Command {
	group := registry.Group("x", "X (Twitter) 免费社媒数据采样（固定走 Monid sft /free/x/*）")

	search := &cobra.Command{
		Use:           "search <query>",
		Short:         "免费检索 X 帖子（sft /free/x/search）",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			limit, _ := cmd.Flags().GetInt("limit")
			input := map[string]any{"query": args[0]}
			if limit > 0 {
				input["limit"] = limit
			}
			return d.runFreeSocial(cmd, "/free/x/search", input, nil)
		},
	}
	search.Flags().Int("limit", 0, "最多返回的帖子条数")
	addOutputFlag(search)
	registry.Mark(search, registry.CallerSession, "")

	group.AddCommand(search)
	return group
}

func tiktokCommand(d Deps) *cobra.Command {
	group := registry.Group("tiktok", "TikTok 免费社媒数据采样（固定走 Monid sft /free/tiktok/*）")

	search := &cobra.Command{
		Use:           "search <query>",
		Short:         "免费检索 TikTok 视频（sft /free/tiktok/search）",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			limit, _ := cmd.Flags().GetInt("limit")
			input := map[string]any{"query": args[0]}
			if limit > 0 {
				input["limit"] = limit
			}
			return d.runFreeSocial(cmd, "/free/tiktok/search", input, nil)
		},
	}
	search.Flags().Int("limit", 0, "最多返回的视频条数")
	addOutputFlag(search)
	registry.Mark(search, registry.CallerSession, "")

	transcript := &cobra.Command{
		Use:           "transcript <video-url-or-id>",
		Short:         "免费抓取 TikTok 视频字幕（sft /free/tiktok/transcript）",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			input := map[string]any{}
			if isHTTPURL(args[0]) {
				input["url"] = args[0]
			} else {
				input["videoId"] = args[0]
			}
			return d.runFreeSocial(cmd, "/free/tiktok/transcript", input, nil)
		},
	}
	addOutputFlag(transcript)
	registry.Mark(transcript, registry.CallerSession, "")

	comments := &cobra.Command{
		Use:           "comments <video-url-or-id>",
		Short:         "免费抓取 TikTok 视频评论（sft /free/tiktok/comments）",
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			limit, _ := cmd.Flags().GetInt("limit")
			input := map[string]any{}
			if isHTTPURL(args[0]) {
				input["url"] = args[0]
			} else {
				input["videoId"] = args[0]
			}
			if limit > 0 {
				input["limit"] = limit
			}
			return d.runFreeSocial(cmd, "/free/tiktok/comments", input, nil)
		},
	}
	comments.Flags().Int("limit", 0, "最多返回的评论条数")
	addOutputFlag(comments)
	registry.Mark(comments, registry.CallerSession, "")

	group.AddCommand(search, transcript, comments)
	return group
}
