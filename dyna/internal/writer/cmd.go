package writer

import (
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/guohaonan-shy/harold-skills/dyna/internal/nexterr"
	"github.com/guohaonan-shy/harold-skills/dyna/internal/registry"
)

const (
	usage      = "usage: dyna writer lint [--profile=seo|blog|essay|tech|social] [--config=<file.json>] [--seo-md=<SEO.md>] [--lang=en|zh] [--format=json|text] <file|dir>..."
	aliasUsage = "usage: dyna seo writing lint [--config=<file.json>] [--seo-md=<SEO.md>] [--lang=en|zh] [--format=json|text] <file|dir>..."
)

const long = `文章（markdown / mdx）的机械检查：句数、逗号、套话、图注和 frontmatter 的缺漏、标记写错、中英两版结构对不上。只查规则能判定的；钩子强不强、论点站不站得住交给评委。

写作场景预设（--profile，默认 seo；--config 叠在其上覆盖）：
  seo（默认）：启用全部规则。
  blog：保留基础 frontmatter（required-fields、image-field）与正文规则，关闭 SEO 专属规则（faqs-field、faq-thin、cta-link、correction-phrasing）。
  essay：允许无 frontmatter，关闭站点与双语规则（required-fields、image-field、faqs-field、faq-thin、cta-link、locale-parity、correction-phrasing）。
  tech：在 essay 基础上再关闭 visual-break、stray-italic。
  social：在 essay 基础上再关闭 visual-break、image-caption、table-div-align。

目录 = 它下面直接的每个 .md / .mdx。文件的语言：--lang，否则看文件名（<slug>.<locale>.md：locale 以 zh 开头或等于配置里的 localePair.zh 是中文，其余英文），否则看正文。

文章的类型：带 --seo-md=<SEO.md 路径>，就按 SEO.md「写作」的类型字段读每个文件 frontmatter 里的类型值，再按类型映射换成通用类型（对比与研究 / 数据研究 / 故事 / 教程）；解析和 dyna seo parse 是同一份。correction-phrasing 只对「对比与研究」的文章跑，maxSentencesPerParagraphByType 按通用类型挑句数线。没带、SEO.md 没写类型字段、文件没有这个字段或值不在映射里：这个文件的 correction-phrasing 不跑，列在输出的 skipped（不算发现，不影响退出码）。

输出（标准输出，默认 JSON；--format=text 打印同一份清单）：{ clean, total, bySeverity: { error, warn, note }, files, skipped（有才有）: [ { file, rule, reason } ], rules: { <规则名>: [ { file, line, severity, message } ] } }，rules 只列查到东西的规则，同一规则内按文件、行排。
退出码：0 一条都没有，1 至少一条，2 用法不对、文件读不了、SEO.md 读不了或配置不合法（原因在标准错误）。

规则：para-sentences、visual-break、bullet-long、transition-density、dash-density、comma-chain、faq-thin、ai-slop、colon-opener、stray-italic、image-caption、required-fields、image-field、faqs-field、locale-parity、table-div-align、tilde-number、numeric-range-hyphen、zh-corner-quote、cta-link、correction-phrasing、negative-parallel、participial-tail；每条都能在配置里关掉。
  zh-corner-quote：中文文件的正文、标题、列表、表格、引用、图注、alt、frontmatter 字符串里出现「」『』；warn；默认开（繁体站在 disableRules 里关）。
  cta-link：fields.cta 配了字段名（例 cta.buttonHref，点号进嵌套）时，缺失 warn，为空、是 # 或含 placeholder error；没配这条不跑。
  correction-phrasing：「对比与研究」的文章里出现「大多数测评都搞错了」这类纠正别人的句式；warn；词表是 wordlists.correctionPhrases。
  negative-parallel：英文正文与列表块里的严格负向平行对比（跳过双引号与非正文块）；单篇命中次数超过 thresholds.maxNegativeParallelPerArticle（默认 1）时逐条报 note。
  participial-tail：英文正文与列表块里的句末空洞分词修饰尾（", highlighting..." 等，跳过双引号与非正文块）；逢出现报 note。

配置（--config，一个 JSON 文件，通常是 SEO.md「写作」的「lint 配置」）：没写的保持默认，写了的列表替换默认列表；不认识的键报错（退出 2）。
  "thresholds": maxSentencesPerParagraph 4、maxSentencesPerParagraphByType {}（键是通用类型，值是句数，对上类型的文件代替 maxSentencesPerParagraph）、visualBreakWords { en 250, zh 400 }、maxBulletWidth 240、maxTransitionsPerSentence 1、maxDashPer100Words 1、maxCommasPerSentence 3、faqMinWords { en 25, zh 40 }、maxNegativeParallelPerArticle 1
  "wordlists": aiSlop / transitions / colonOpeners / correctionPhrases，各有 { en: [...], zh: [...] }
  "fields": required ["title","excerpt"]、image ["cover","ogImage"]、faqs "faqs"、faqAnswer "a"、captionAttribute "title"、cta ""（空 = cta-link 不跑）
  "localePair": { en "en", zh "zh-CN", requireBoth false }
  "italic": { exemptFirstBlockquote true }
  "disableRules": []`

// Deps is what the command reaches outside the process through.
type Deps struct {
	Stdout io.Writer
	// ReadTypes reads SEO.md's 写作 type field and type mapping (the seo package parses SEO.md; this package cannot
	// import it). Without it `--seo-md` is a usage error.
	ReadTypes func(seoMd string) (Types, error)
}

func (d Deps) out() io.Writer {
	if d.Stdout == nil {
		return os.Stdout
	}
	return d.Stdout
}

func bad(msg string) error { return &nexterr.Exit{Code: 2, Msg: msg} }

// Command is the top-level `writer` module.
func Command(d Deps) *cobra.Command {
	root := registry.Group("writer", "文章的机械写作检查与结构计数（支持按写作场景切换 --profile）")
	root.AddCommand(newLintCommand(d, true, usage))
	root.AddCommand(newMapCommand(d, mapUsage))
	return root
}

// AliasCommand is the `writing` compatibility group under `seo`, forwarding to `writer` with profile fixed to seo.
func AliasCommand(d Deps) *cobra.Command {
	root := registry.Group("writing", "站点文章的写作检查（dyna writer 的兼容别名，默认 --profile=seo）")
	root.AddCommand(newLintCommand(d, false, aliasUsage))
	root.AddCommand(newMapCommand(d, aliasMapUsage))
	return root
}

func newLintCommand(d Deps, withProfile bool, usageStr string) *cobra.Command {
	use := "lint [--config=<file.json>] [--seo-md=<SEO.md>] <file|dir>..."
	if withProfile {
		use = "lint [--profile=seo|blog|essay|tech|social] [--config=<file.json>] [--seo-md=<SEO.md>] <file|dir>..."
	}
	lint := &cobra.Command{
		Use:           use,
		Short:         "文章的机械检查（句数、逗号、套话、图注、frontmatter、中英结构）：一条都没有退出 0，有发现退出 1，用法或配置不对退出 2",
		Long:          long,
		Args:          cobra.ArbitraryArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return bad(usageStr)
			}
			lang, _ := cmd.Flags().GetString("lang")
			if lang != "" && lang != "en" && lang != "zh" {
				return bad("--lang must be en or zh\n" + usageStr)
			}
			format, _ := cmd.Flags().GetString("format")
			if format != "json" && format != "text" {
				return bad("--format must be json or text\n" + usageStr)
			}
			profile := "seo"
			if withProfile {
				profile, _ = cmd.Flags().GetString("profile")
			}
			var user any
			if path, _ := cmd.Flags().GetString("config"); path != "" {
				raw, err := os.ReadFile(path)
				if err == nil {
					user, err = parseJSON(raw)
				}
				if err != nil {
					return bad(fmt.Sprintf("cannot read config %s: %v", path, err))
				}
			}
			cfg, err := MergeConfigWithProfile(profile, user)
			if err != nil {
				return bad(err.Error())
			}
			var types *Types
			if path, _ := cmd.Flags().GetString("seo-md"); path != "" {
				if d.ReadTypes == nil {
					return bad("--seo-md is not available in this build")
				}
				t, err := d.ReadTypes(path)
				if err != nil {
					return bad(err.Error())
				}
				types = &t
			}
			report, err := LintPaths(args, cfg, lang, types)
			if err != nil {
				return bad(err.Error())
			}
			if format == "text" {
				fmt.Fprintln(d.out(), report.Text())
			} else {
				fmt.Fprintln(d.out(), report.JSON())
			}
			if !report.Clean {
				return &nexterr.Exit{Code: 1}
			}
			return nil
		},
	}
	if withProfile {
		lint.Flags().String("profile", "seo", "写作场景预设：seo / blog / essay / tech / social（默认 seo）；--config 叠在预设之上覆盖")
	}
	lint.Flags().String("config", "", "覆盖默认值的 JSON 配置文件（SEO.md「写作」的「lint 配置」）")
	lint.Flags().String("seo-md", "", "SEO.md 的路径：按「写作」的类型字段和类型映射判每篇文章的通用类型（correction-phrasing、按类型的句数线用它）")
	lint.Flags().String("lang", "", "强制语言：en 或 zh；不给就看文件名，再看正文")
	lint.Flags().String("format", "json", "json 或 text")
	lint.SetFlagErrorFunc(func(*cobra.Command, error) error { return bad(usageStr) })
	registry.Mark(lint, registry.CallerSession, "")
	return lint
}
