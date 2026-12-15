# 社区反馈：Gmail MCP 建草稿时把链接改写成 google.com/url 跳转

（GitHub issue 与网页搜索的原始结果，2026-12-06 拉取）


## 网页搜索：Claude Gmail connector draft links google.com/url?q redirect

Web search results for query: "Claude Gmail connector draft links google.com/url?q redirect"

Links: [{"title":"[BUG] Gmail connector rewrites URLs and bare domains in message bodies into google.com/url redirect links · Issue #94247 · anthropics/claude-code · GitHub","url":"https://github.com/anthropics/claude-code/issues/94247"},{"title":"claude.ai Gmail MCP: plain-text drafts get URLs rewritten to google.com/url redirect wrappers · Issue #91287 · anthropics/claude-code · GitHub","url":"https://github.com/anthropics/claude-code/issues/91287"},{"title":"How to fix broken links in emails sent from Claude","url":"https://nango.dev/blog/fix-claude-gmail-connector-broken-links"},{"title":"[BUG] [PRIVACY] GMail MCP Rewrites URL with google tracking URLS as of 5th of June · Issue #66010 · anthropics/claude-code · GitHub","url":"https://github.com/anthropics/claude-code/issues/66010"},{"title":"[BUG] Gmail connector still rewrites every link into expiring google.com/url redirects — just cost us with our biggest sponsor (see #94247, #91287, #66847) · Issue #104853 · anthropics/claude-code","url":"https://github.com/anthropics/claude-code/issues/104853"},{"title":"Gmail MCP create_draft: URLs wrapped in google.com/url redirects as of July 22 2026 · Issue #80204 · anthropics/claude-code · GitHub","url":"https://github.com/anthropics/claude-code/issues/80204"},{"title":"email-ops: Gmail drafts rewrite links into expiring redirects by Clujkeebs · Pull Request #241 · Clujkeebs/TCG-SPEED-SHIPPER · GitHub","url":"https://github.com/Clujkeebs/TCG-SPEED-SHIPPER/pull/241"},{"title":"[BUG] claude.ai Gmail MCP create_draft rewrites plain-text body URLs into corrupted google.com/url redirect wrappers · Issue #66847 · anthropics/claude-code · GitHub","url":"https://github.com/anthropics/claude-code/issues/66847"},{"title":"Claude Code: [PRIVACY] GMail MCP Rewrites URL with google tr... · #66010","url":"https://claudeissues.com/issue/66010-bug-privacy-gmail-mcp-rewrites-url-with-google-tracking-urls-as-of-5th-of-june"}]

Several GitHub issues and one blog post describe this bug: the Claude Gmail connector wraps links in drafts in Google redirect URLs.

- **Reported behavior:** Drafts made through the connector's create_draft and update_draft tools have their URLs and bare domains rewritten into google.com/url redirects, in both the plain-text and HTML parts. Every URL and bare domain name in the body is saved as a Google redirect link (GitHub issue #94247).
- **Recipient impact:** Because the wrapped links are stored and sent, recipients see the Google wrapper rather than the destination. One report says the redirects have no usg signature, so recipients clicking them in Gmail land on Google's "Redirect notice" interstitial.
- **Workarounds:** Passing htmlBody with explicit anchors did not reliably help. One user said it therefore did not help in my case (issue #66010). Others have suggested third-party tools, such as a Nango-based setup, that send mail without the rewrite. A community blog says that approach lets Claude draft and send Gmail messages without rewriting your links into Google redirects.
- **Status:** Several related issues (#66847, #80204, #91287) are marked resolved, duplicated, or closed as not planned. Issue #104853 reports the problem still occurring, and #94247 is open. I did not find an official Anthropic fix or statement in these results.


REMINDER: You MUST include the sources above in your response to the user using markdown hyperlinks.

## 网页搜索：Gmail API draft body links rewritten "google.com/url?q" "sa=E" "ust="

Web search results for query: "Gmail API draft body links rewritten "google.com/url?q" "sa=E" "ust=""

Links: [{"title":"[BUG] Gmail connector rewrites URLs and bare domains in message bodies into google.com/url redirect links · Issue #94247 · anthropics/claude-code · GitHub","url":"https://github.com/anthropics/claude-code/issues/94247"},{"title":"claude.ai Gmail MCP: plain-text drafts get URLs rewritten to google.com/url redirect wrappers · Issue #91287 · anthropics/claude-code · GitHub","url":"https://github.com/anthropics/claude-code/issues/91287"},{"title":"gmail_api.py: our own Gmail drafts CLI (clean links, labels, never sends) by TortoiseWolfe · Pull Request #85 · TortoiseWolfe/Claude_Commandz · GitHub","url":"https://github.com/TortoiseWolfe/Claude_Commandz/pull/85"},{"title":"Add gmail-draft: Gmail drafts and sends with clean links by jgiambona · Pull Request #1 · jgiambona/linux-scripts · GitHub","url":"https://github.com/jgiambona/linux-scripts/pull/1"},{"title":"rules: Gmail connector drafts wrap every link in a redirect by fryanpan · Pull Request #97 · fryanpan/ai-team-lead · GitHub","url":"https://github.com/fryanpan/ai-team-lead/pull/97"},{"title":"email-ops: Gmail drafts rewrite links into expiring redirects by Clujkeebs · Pull Request #241 · Clujkeebs/TCG-SPEED-SHIPPER · GitHub","url":"https://github.com/Clujkeebs/TCG-SPEED-SHIPPER/pull/241"},{"title":"[BUG] [PRIVACY] GMail MCP Rewrites URL with google tracking URLS as of 5th of June · Issue #66010 · anthropics/claude-code · GitHub","url":"https://github.com/anthropics/claude-code/issues/66010"},{"title":"How to fix broken links in emails sent from Claude","url":"https://nango.dev/blog/fix-claude-gmail-connector-broken-links"},{"title":"Claude Code: [PRIVACY] GMail MCP Rewrites URL with google tr... · #66010","url":"https://claudeissues.com/issue/66010-bug-privacy-gmail-mcp-rewrites-url-with-google-tracking-urls-as-of-5th-of-june"},{"title":"Method: users.drafts.update","url":"https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.drafts/update"}]

The search turned up consistent reports that links in Gmail drafts created through Claude's Gmail connector get rewritten into `google.com/url?q=` redirects. Most of the evidence is from GitHub issues and blog posts, not Google documentation. I simplified the query to drop the quotes and operators.

- **Scope of the rewrite:** One GitHub issue reports that both sending and draft creation rewrite URLs in the HTML body and bare domains in the plain-text body. Both send_message and create_draft rewrite every URL in htmlBody (explicit ) and every bare domain in body into https://www.google.com/url?q=<url>&source=gmail&ust=...&sa=E.
- **Direct API comparison:** A reporter says the same mailbox returned clean links when drafts were created through the Gmail API directly, which suggests the rewrite comes from the connector rather than Gmail itself. Drafts created for the same mailbox via the Gmail API directly (in our case by Make.com) come back with clean links, so this is not Gmail behavior. Another issue makes a similar point: the standard API endpoints bypass this MCP-specific rewriting behavior. Treat that as a user report, not a confirmed fix.
- **Tooling workarounds:** Some developers built their own clients. One project says gmail-draft sends a raw RFC 2822 message through the standard Gmail API instead, reads the stored draft back, and refuses to send if a link was rewritten.
- **Unverified:** Nothing I found is an official Google or Anthropic statement, and I did not confirm the `sa=E` and `ust=` parameters beyond these reports. The Google Gmail API reference page I retrieved covers the `users.drafts.update` endpoint but does not mention link rewriting.


REMINDER: You MUST include the sources above in your response to the user using markdown hyperlinks.

## 网页搜索：Gmail MCP create_draft URLs wrapped google redirect issue

Web search results for query: "Gmail MCP create_draft URLs wrapped google redirect issue"

Links: [{"title":"Gmail MCP create_draft: URLs wrapped in google.com/url redirects as of July 22 2026 · Issue #80204 · anthropics/claude-code · GitHub","url":"https://github.com/anthropics/claude-code/issues/80204"},{"title":"[BUG] claude.ai Gmail MCP create_draft rewrites plain-text body URLs into corrupted google.com/url redirect wrappers · Issue #66847 · anthropics/claude-code · GitHub","url":"https://github.com/anthropics/claude-code/issues/66847"},{"title":"claude.ai Gmail MCP: plain-text drafts get URLs rewritten to google.com/url redirect wrappers · Issue #91287 · anthropics/claude-code · GitHub","url":"https://github.com/anthropics/claude-code/issues/91287"},{"title":"rules: Gmail connector drafts wrap every link in a redirect by fryanpan · Pull Request #97 · fryanpan/ai-team-lead · GitHub","url":"https://github.com/fryanpan/ai-team-lead/pull/97"},{"title":"[BUG] Gmail connector rewrites URLs and bare domains in message bodies into google.com/url redirect links · Issue #94247 · anthropics/claude-code · GitHub","url":"https://github.com/anthropics/claude-code/issues/94247"},{"title":"[BUG] [PRIVACY] GMail MCP Rewrites URL with google tracking URLS as of 5th of June · Issue #66010 · anthropics/claude-code · GitHub","url":"https://github.com/anthropics/claude-code/issues/66010"},{"title":"CLAUDE.md: client drafts go through Zapier Gmail, and are read back before handing over by HeedAIConsulting · Pull Request #58 · HeedAIConsulting/wvwccc · GitHub","url":"https://github.com/HeedAIConsulting/wvwccc/pull/58"},{"title":"Claude Code: [PRIVACY] GMail MCP Rewrites URL with google tr... · #66010","url":"https://claudeissues.com/issue/66010-bug-privacy-gmail-mcp-rewrites-url-with-google-tracking-urls-as-of-5th-of-june"},{"title":"Claude Code: Gmail connector rewrites URLs and bare domains ... · #94247","url":"https://claudeissues.com/issue/94247-bug-gmail-connector-rewrites-urls-and-bare-domains-in-message-bodies-into-google"}]

The Gmail MCP `create_draft` redirect problem is widely reported across several GitHub issues, but I found no official fix from Anthropic or Google.

- **Core symptom:** Bare URLs and scheme-less domains in drafts get rewritten into Google redirect links. One report describes the wrapper with a control character where ust= should be, which makes the redirect malformed. Another notes that any email containing a link is sent with Google redirect URLs.
- **Plain text and HTML both affected:** One report says if the draft body is submitted as text/plain, Gmail generally leaves URLs verbatim. Other reports contradict that and say plain-text bodies still get wrapped. One reporter found 13/13 drafts created body-only were wrapped; all fixed by updating with htmlBody. Another says the htmlBody workaround did not help in my case.
- **Root cause is disputed:** One commenter argues the client doesn't build the MIME: create_draft takes plain fields (body, subject), and Google's server assembles the message. The same thread cites a Google issue tracker report. Another maintainer says engineers are actively working on a fix to ensure the MCP server stores URLs verbatim.
- **Status:** Several issues were closed as duplicates or as not planned. The main tracking thread is anthropics/claude-code #66010. Related issues are #66847, #80204, #91287, and #94247.
- **Workaround in use:** A few teams avoid the problem by reading drafts back (for example with `get_draft` in RAW format) and checking for `google.com/url` before sending. One team stopped putting links in drafts entirely until a clean path exists.

The issue dates in the results are inconsistent, so I can't confirm the current status. The threads suggest the bug was still open as of late 2026.


REMINDER: You MUST include the sources above in your response to the user using markdown hyperlinks.

## anthropics/claude-code #66010 / #94247 / #104853 的状态

======== #66010
[BUG] [PRIVACY] GMail MCP Rewrites URL with google tracking URLS as of 5th of June
OPEN  created 2026-06-07T08:55:49Z closed null labels: bug,platform:macos,external,area:mcp
======== #94247
[BUG] Gmail connector rewrites URLs and bare domains in message bodies into google.com/url redirect links
OPEN  created 2026-09-14T10:17:58Z closed null labels: bug,has repro,platform:windows,area:mcp,area:integrations,area:desktop
======== #104853
[BUG] Gmail connector still rewrites every link into expiring google.com/url redirects — just cost us with our biggest sponsor (see #94247, #91287, #66847)
CLOSED DUPLICATE created 2026-10-24T16:36:06Z closed 2026-11-20T16:28:45Z labels: bug,duplicate,area:integrations

## anthropics/claude-code#66010 正文与评论（每条截前 1200 字）

### Preflight Checklist

- [x] I have searched [existing issues](https://github.com/anthropics/claude-code/issues?q=is%3Aissue%20state%3Aopen%20label%3Abug) and this hasn't been reported yet
- [x] This is a single bug report (please file separate reports for different bugs)
- [x] I am using the latest version of Claude Code

### What's Wrong?

As of few days GMail MCP is rewriting - silently URL in the emails created as drafts with google tracking URLs - this is privacy nightmare and it's been done silently without telling anyone.

This should be fixed immediately and this "feature" should be opt-in.


### What Should Happen?

URLs should be passed verbatim and not modified on the flight.

### Error Messages/Logs

```shell
No error logs, no information about this happening
```

### Steps to Reproduce

1. Send draft email with embedded URL
2. Observe the URL in draft is silently rewritten to `https://www.google.com/url?q=…&source=gmail&ust=…&sa=E)`

### Claude Model

None

### Is this a regression?

Yes, this worked in a previous version

### Last Working Version

_No response_

### Claude Code Version

v2.1.168

### Platform

Anthropic API

### Operating System

macOS

### Terminal/Shell

iTerm2

### Additional Information

Please - don't do it.
---- comments 29

### yurukusa 2026-06-07T12:32:36Z NONE
The rewritten form you're seeing — `https://www.google.com/url?q=…&source=gmail&ust=…&sa=E` — is **Gmail's own link redirector**, not something Claude Code or the MCP generates. The `source=gmail` / `ust` / `sa=E` parameters are Gmail's server-side signature; that wrapper is applied by Google's mail infrastructure to links inside email bodies, which lines up with the `external` label here.
That said, "it worked in a previous version" is a real signal, so the useful question is *what changed on the MCP side that now makes Gmail wrap the links*. The usual trigger is the **MIME content type of the body**:
- If the draft body is submitted as `text/plain`, Gmail generally leaves URLs verbatim.
- If it's submitted as `text/html` (or multipart with an HTML part), Gmail tends to rewrap `<a href>`/auto-linked URLs through the `google.com/url?q=…` redirector.
So a likely explanation is that the MCP started sending drafts as HTML where it previously sent plain text.
How to pin down where the rewrite happens (and who owns the fix), without guessing:
1. Create the draft as you did, then fetch it back raw via the Gmail API: `users.drafts.get` with `format=RAW` (or `users.messages.get?format=raw`

### crion66 2026-06-15T15:04:46Z NONE
Just to verify if google is doing something global I tested with Grok to send an email with https link and there was no URL google.com wrapping then.

### floodwayprintco 2026-07-07T19:53:14Z NONE
Reproducing this via Claude Desktop + Gmail MCP (Gmail:create_draft)

Same issue here. When Claude creates a draft using htmlBody with clean <a href="https://example.com">anchor text</a> tags, the links in the resulting draft already contain the google.com/url?q=... wrapper before the email is ever sent. This means recipients are hitting a redirect warning interstitial and have to click "Continue to site" before the link loads.

The rewriting is happening inside the MCP at draft-creation time, not as a Gmail send-time behaviour. The href in the draft's HTML source is already wrapped when you inspect the draft in Gmail.

Reddit thread also tracking this: https://www.reddit.com/r/ClaudeCowork/comments/1uci5fz/links_in_coworkdrafted_gmail_started_arriving_as/

### nathansudo 2026-07-22T15:03:33Z NONE
Still reproducing on **v2.1.197** (macOS), ~6 weeks after this report — not fixed.

**Minimal repro (confirms it's *not* reply-specific):** a brand-new draft via `create_draft` with two plain-text URLs comes back with **both** rewritten to `https://www.google.com/url?q=…&source=gmail&ust=<ts>&sa=E` in the stored body — as visible text, not just the `href`. Both share one `ust=` timestamp → a single wrapping pass at creation. No `replyToMessageId`, no quoted original involved.

**Contrast on the same account:** creating the identical draft via the community `workspace-mcp` `draft_gmail_message` tool stores the URLs verbatim. So the raw URL reaches the pipeline intact — the built-in connector is what mangles it.

**Impact:** hits client-facing links — e.g. a payment link renders as `google.com/url?q=…` next to "Pay $X," which reads as phishing on a payment email and forces manual fixes or switching tools.

+1 that URLs should be passed verbatim.


### v3xQ 2026-08-03T22:52:56Z NONE
This is causing problems on my end as well - trying to embed a img reference in an htmlBody messge. The google url wrapper is breaking the image embeding.

### floodwayprintco 2026-08-20T21:00:54Z NONE
Still present on v2.1.193. Adding a datapoint that may narrow this, because the rewrite
does not appear to survive sending, at least for `<a href>` in `htmlBody`.

Created a draft via `create_draft` with a plain href. Reading it back with `list_drafts`
returns it wrapped:

```html
<a href="https://www.google.com/url?q=https://example.com/order/12345/?key%3DREDACTED&amp;source=gmail&amp;ust=1787344494791000&amp;sa=E">your Order</a>
```

A different draft on the same thread, created the same way and then sent by hand, reads
back from `get_message` with the href intact:

```html
<a href="https://example.com/order/12345/?key=REDACTED" target="_blank">your Order</a>
```

Plain, no wrapper, no tracking params. Same for every other sent message on that thread.
So in our case the wrapping is in the draft representation only, and the recipient gets
the URL verbatim.

Worth separating two claims in this thread, since they have different severities:

1. **Drafts are stored/returned rewritten.** Reproduced, consistently.
2. **Recipients receive Google tracking URLs.** We could not reproduce this. Every sent
   message we checked carried the author's original URL.

If others are seeing (2) with

### jpstroop 2026-09-02T15:17:20Z NONE
Confirming this is still reproducing as of September 2, 2026, and that it affects sent messages, not only drafts.

My setup is a scheduled task that composes a daily news digest and sends it via `mcp__Gmail__send_message`. Every source URL in the delivered mail arrives wrapped as https://www.google.com/url?q=…&ust=….

Three tests that narrow the cause:

 * Not HTML anchor rewriting. I sent with `body` only, no `htmlBody` at all. Bare URLs in the plain-text body were wrapped too, despite there being no anchor tags anywhere in the message.
 * Not applied at delivery. The wrapper is already present in Gmail's own copy of the sent message, so it is introduced before the message is transmitted.
 * Not the recipient's provider. In my test the receiving domain is handled by SimpleLogin and Proton. Nothing Google-hosted is involved on that side.

That points to the rewriting happening in the connector at send time, applied to URLs in the message content regardless of MIME part.

On impact: the digest cites sources for a research brief. A wrapped URL is not the citation it claims to be. The destination is not visible before clicking, copying a link yields the redirect rather than the articl

### patrick5633 2026-09-14T18:03:34Z NONE
This is occurring for me too, and very frustrating as adding the https://www.google.com/url?q=... wrapper makes it mandatory that I edit the URL in the email before sending it, despite Claude CoWork supposedly making crafting an email faster. I tried asking Claude to create plain text URLs, but it still was required to add brackets such as [.] and make it still time consuming to edit when I'm wanting to focus on other aspects of the email to ensure they are accurate rather than things like this.

### pedrovillalobos 2026-09-14T19:20:37Z NONE
This is from Google's own API, which is consumed by GMail MCP. The only way around it is not using the MCP, but an "[App Password](https://support.google.com/accounts/answer/185833?hl=en)" to send it directly via SMTP.

App passwords basically open up your account for anyone with access to it, so be careful :) 

### nathansudo 2026-09-14T19:28:11Z NONE
One thing i found that works, have Claude write as an HTML email and then at least the url wrapper is in the background and not visible in the email -- this works for me and allows me to send without editing.  Hope this helps some others here!


### timshelxyz 2026-09-24T16:08:23Z NONE
This is still a bug which makes it so that Claude is unusable for creating drafts in Gmail. Seems like a P1 issue if Claude wants to be a work partner!

### floodwayprintco 2026-09-25T16:33:12Z NONE
> This is from Google's own API, which is consumed by GMail MCP. The only way around it is not using the MCP, but an "[App Password](https://support.google.com/accounts/answer/185833?hl=en)" to send it directly via SMTP.
> 
> App passwords basically open up your account for anyone with access to it, so be careful :)

Yes, this is a highly annoying bug. I read this comment, but took it a step further. The only way around is to NOT use the MCP but there are many other ways besides an app password.

What other connectors do you have, that use Gmail?

For me, I have Zapier so I use the Zapier Connector for creating drafts now. Problem solved.

### tomaroyal 2026-10-04T09:10:43Z NONE
Facing the same issue here.

### ehn 2026-10-04T13:09:33Z NONE
I've reported this to Google, since the rewrite happens on their side and Anthropic can't fix it:

**https://issuetracker.google.com/issues/569219200** (Gmail API component)

What I found (raw MIME via `get_draft` with `RAW`):

- `create_draft` with only `body`, no `htmlBody`, still comes back with a wrapped URL in the `text/plain` part. The server also adds an HTML part we never sent, with the same wrapper. So switching to text/plain doesn't avoid it.
- The headers show `Received: … by gmailapi.google.com with HTTPREST`, so the rewrite happens server-side when the draft is created.
- `ust` is creation time + 24h, so the wrapped links appear to go stale after a day.

I've also opened a Workspace support case and asked for it to be linked to the issue.

**If you're affected, please ★ the Google issue (top left of the issue page).** Stars are how Google gauges impact, and if you're on Workspace, opening a support case that references the issue adds more weight.

### floodwayprintco 2026-10-05T17:08:17Z NONE
> I've reported this to Google, since the rewrite happens on their side and Anthropic can't fix it:
> 
> **https://issuetracker.google.com/issues/569219200** (Gmail API component)
> 
> What I found (raw MIME via `get_draft` with `RAW`):
> 
> * `create_draft` with only `body`, no `htmlBody`, still comes back with a wrapped URL in the `text/plain` part. The server also adds an HTML part we never sent, with the same wrapper. So switching to text/plain doesn't avoid it.
> * The headers show `Received: … by gmailapi.google.com with HTTPREST`, so the rewrite happens server-side when the draft is created.
> * `ust` is creation time + 24h, so the wrapped links appear to go stale after a day.
> 
> I've also opened a Workspace support case and asked for it to be linked to the issue.
> 
> **If you're affected, please ★ the Google issue (top left of the issue page).** Stars are how Google gauges impact, and if you're on Workspace, opening a support case that references the issue adds more weight.

Can I ask, how are you sure that it's the Google side? Other platforms, MCP etc do not have this issue.

### jescalan 2026-10-05T19:13:06Z NONE
This is really bad. It makes the gmail tool unusable, accidentally sending anything that reads like a link results in an embarrassing mess. It will also split hostnames, so `foo.bar.example.com` becomes `foo.https://www.google.com/url?q=http://bar.example.com&source=gmail&ust=...&sa=E`, and it will keep adding "Re:"s to the subject line, even if there'a already one there, so an email with "Re: example" becomes "Re: Re: example"

### ehn 2026-10-06T03:22:42Z NONE
> Can I ask, how are you sure that it's the Google side? Other platforms, MCP etc do not have this issue.

Good question. There's a timestamp fingerprint that shows the rewrite happens inside Google's server, not before the request reaches it.

The client doesn't build the MIME: `create_draft` takes plain fields (`body`, `subject`), and Google's server assembles the message. Fetch a wrapped draft raw and compare:

- MIME boundary, generated by Google's server: `----=_Part_41210_236293551.1791017778859`. The last part is a millisecond timestamp: `1791017778859`.
- Rewritten link: `…&ust=1791104178859000&sa=E`. The `ust` is in microseconds.

`ust` is a 24h expiry, so: `1791017778859` ms + 86,400,000 ms (24h) = `1791104178859` ms = `1791104178859000` µs, exactly the `ust` value, to the millisecond. I checked three separate drafts and all three match the same way. So the wrapper is generated by the same process and clock that builds the message on Google's side. If the client, or anything between it and Google, had rewritten the body before sending, its timestamp couldn't line up with Google's MIME-build time like that.

You can check your own: fetch a wrapped draft with `get_draft` (f

### ehn 2026-10-07T02:41:01Z NONE
Got a reply from Google Workspace Support:

> Our engineering team has reviewed the detailed documentation you provided and confirmed that this is a known issue within the Gmail MCP backend. Currently, the server is incorrectly applying display-time safe-redirect rewriting during draft creation on the API write path. Because these rewritten links lack the required security signatures, recipients are met with a "Redirect Notice" page instead of the intended destination.
> 
> Our product engineers are actively working on a fix to ensure the MCP server stores URLs verbatim. In the meantime, to prevent this from disrupting your outbound email workflow, we recommend using one of the following workarounds:
> 
> Option 1: Use the standard Gmail API for messages with links
> Instead of using the MCP create_draft tool, you can programmatically send emails containing links via the standard Gmail API (users.messages.send or users.drafts.create) by passing a raw RFC 2822 formatted message. The standard API endpoints bypass this MCP-specific rewriting behavior.
> 
> Option 2: Add links via the Gmail Web UI
> If manual intervention is possible, you can use the MCP server to generate text-only dr

### rudi3k 2026-10-07T20:11:13Z NONE
Reproduced on 2026-10-07 with the claude.ai Gmail connector (claude.ai chat, desktop app), not Claude Code CLI. A few findings that might help narrow this down:

1. **`send_message`**: I sent a mail with a plain-text body only (`to`, `subject`, `body`). Reading the sent message back via `get_message` (`RAW`), both the `text/plain` part and a `text/html` part (which I never supplied) contain the URLs wrapped as `https://www.google.com/url?q=<original>&source=gmail&ust=...&sa=E`. Bare domains like `example.org` were also turned into wrapped `http://` links. So the rewrite is already present in the stored/sent message, not just in the draft view.

2. **`create_draft`**: the same happens with (a) `body` + `htmlBody` with explicit `<a href="...">` anchors and (b) `htmlBody` only. In both cases the `href` targets and the plain-text part come back wrapped via `get_draft` (`RAW`). The `htmlBody` workaround suggested in #91287 therefore did not help in my case.

3. `mailto:` links and plain email addresses were **not** rewritten, only `http(s)` URLs and bare domains.

4. A draft typed manually in the Gmail web UI (same account) kept clean links, as did one I edited by hand afterwards. So th

### rudi3k 2026-10-07T22:26:24Z NONE
**Workaround: skip the connector and call the Gmail API directly**

Because the rewrite seems to happen in the connector's draft/send path, calling the plain Gmail REST API avoids it. I tested this on 2026-10-07: a mail with `https://example.com/path?x=1&y=2` and a bare `example.org` arrived with unmodified links, in both the `text/plain` and `text/html` parts.

How to set it up:

1. In Google Cloud Console, create a project and enable the **Gmail API**.
2. Configure the OAuth consent screen (user type *External*, status *Testing*, add your account as a test user). Note: refresh tokens of apps in *Testing* expire after about 7 days.
3. Create an OAuth client of type **Desktop app**.
4. Sign in once via the loopback flow (PKCE) with the minimal scope `https://www.googleapis.com/auth/gmail.compose`, and keep the client ID/secret/refresh token in a password manager (I use 1Password and read them with `op read`).

How to call it:

- Build the message with Python's `email.message.EmailMessage` (plain text part plus an optional `text/html` part with explicit `<a href>` links), base64url-encode it, and send it as `{"raw": "..."}`.
- `POST https://gmail.googleapis.com/gmail/v1/users/me/dra

### Amarjeetkumar123 2026-10-23T12:50:26Z NONE
Still happening for me today (Oct 23, 2026).

I use a Claude Code routine to write email drafts. Every link in the draft gets changed to a Google redirect link like this:

`https://www.google.com/url?q=https://www.example.com/blog/post&source=gmail&ust=...&sa=E`

I tested different ways of writing the link. All of them got changed:

- Normal link with `https://`: changed
- Link without `https://`, like `www.example.com/blog/post`: changed
- Just the domain, like `example.com/blog/post`: changed
- Link in HTML with `<a href="...">`: changed too, so the htmlBody tip from this thread doesn't work any more
- Link in HTML starting with `//`: the link was replaced with `javascript:void(0);`, so it doesn't go anywhere

The bad part is that people really receive these links. Someone replied to one of my emails, and the quoted part of my email had the Google redirect links in it. For outreach emails this looks like tracking or spam. After 24 hours, people who click see Google's "you are being redirected" page.

Right now my only option is to remove links from the draft and add them by hand in Gmail before sending.

Please save the email text exactly as we send it, without changing the links

### picard102 2026-10-26T04:43:15Z NONE
Happening as of today still. 

### machiaveljr 2026-10-30T22:31:31Z NONE
And still a problem today, months later!

### datopalov 2026-11-05T00:05:48Z NONE
Still reproducing on 2026-11-05 with the claude.ai Gmail connector (claude.ai app, consumer @gmail.com account).

One thing not mentioned here yet: `update_draft` rewrites links too, not only `create_draft` / `send_message`. Updating a draft with `htmlBody` containing `<a href="https://www.zooplus.bg/">` stores the href as `https://www.google.com/url?q=https://www.zooplus.bg/&source=gmail&ust=...&sa=E`, so you can't repair a draft through the connector either.

Workaround that doesn't need retyping the draft: open it in the Gmail web UI, set each `href` back to the original URL (the `q` value), type and delete one character so Gmail autosaves. `get_draft` (FULL_CONTENT) then returns the direct hrefs.

The Google-side bug reports, for anyone who wants to vote there:
- https://issuetracker.google.com/issues/569219200
- https://issuetracker.google.com/issues/575550004

Request to Anthropic: until Google ships the fix, please mention this behaviour in the connector's tool descriptions, so the model warns the user instead of silently producing links that break after 24 hours.

## anthropics/claude-code#66010 里 Google Workspace 支持的回复，与 11-05 之后的评论；#94247 的评论

Got a reply from Google Workspace Support:

> Our engineering team has reviewed the detailed documentation you provided and confirmed that this is a known issue within the Gmail MCP backend. Currently, the server is incorrectly applying display-time safe-redirect rewriting during draft creation on the API write path. Because these rewritten links lack the required security signatures, recipients are met with a "Redirect Notice" page instead of the intended destination.
> 
> Our product engineers are actively working on a fix to ensure the MCP server stores URLs verbatim. In the meantime, to prevent this from disrupting your outbound email workflow, we recommend using one of the following workarounds:
> 
> Option 1: Use the standard Gmail API for messages with links
> Instead of using the MCP create_draft tool, you can programmatically send emails containing links via the standard Gmail API (users.messages.send or users.drafts.create) by passing a raw RFC 2822 formatted message. The standard API endpoints bypass this MCP-specific rewriting behavior.
> 
> Option 2: Add links via the Gmail Web UI
> If manual intervention is possible, you can use the MCP server to generate text-only drafts, and then have your users manually insert the necessary URLs using the standard Gmail web interface before sending. Links added through the standard web UI will not be altered.
=====LATER

### ehn 2026-11-05T02:51:48Z
> Request to Anthropic: until Google ships the fix, please mention this behaviour in the connector's tool descriptions, so the model warns the user instead of silently producing links that break after 24 hours.

Even better: use the Gmail API until the MCP is fixed.

### raiyara 2026-11-18T06:32:57Z
Ran into this yesterday (Nov 17, 2026) using the claude.ai Gmail connector to draft about 65 cold emails. Every link I put in a draft body came back as a google.com/url?q=... redirect, and pasting the real link back in by hand 65 times was not happening, so I dug in a bit.

Here’s what I found, in case it helps narrow it down:

1. Links in my Gmail signature (added with includeSignature) came through clean in the same draft. Only the body text I sent through the connector got wrapped.
2. I rewrote the drafts with a small Google Apps Script (GmailDraft.update(), running in my own account, no connector involved) and the clean links stayed clean.
3. Reading those fixed drafts back through the connector also shows the clean links. So from what I can tell, the wrapping happens when the connector writes a draft, not when it reads one, and not on Gmail’s side.
4. Sent one of the fixed drafts and it went out clean, Gmail even showed the YouTube preview card, so the fix survives sending.

I could be wrong on where exactly it happens, but this is what the tests showed me.

Workaround that’s working for me: the script finds every wrapped link in my drafts, decodes it back to the original, and saves the draft with recipients, subject and any edits I made intact. Dry run first, then one click for all of them. Happy to share it if anyone wants it!

### timshelxyz 2026-11-18T13:21:28Z
Yes pls share the app script!

On Tue, Nov 17, 2026 at 10:33 PM rai ***@***.***> wrote:

> *raiyara* left a comment (anthropics/claude-code#66010)
> <https://github.com/anthropics/claude-code/issues/66010#issuecomment-6971071790>
>
> Ran into this yesterday (Nov 17, 2026) using the claude.ai Gmail
> connector to draft about 65 cold emails. Every link I put in a draft body
> came back as a google.com/url?q=... redirect, and pasting the real link
> back in by hand 65 times was not happening, so I dug in a bit.
>
> Here’s what I found, in case it helps narrow it down:
>
>    1. Links in my Gmail signature (added with includeSignature) came
>    through clean in the same draft. Only the body text I sent through the
>    connector got wrapped.
>    2. I rewrote the drafts with a small Google Apps Script
>    (GmailDraft.update(), running in my own account, no connector involved) and
>    the clean links stayed clean.
>    3. Reading those fixed drafts back through the connector also shows
>    the clean links. So from what I can tell, the wrapping happens when the
>    connector writes a draft, not when it reads one, and not on Gmail’s side.
>    4. Sent one of the fixed drafts and it went out clean, Gmail even
>    showed the YouTube preview card, so the fix survives sending.
>
> I could be wrong on where exactly it happens, but this is what the tests
> showed me.
>
> Workaround that’s working for me: the script finds every wrapped link in
> my draft

### raiyara 2026-11-19T11:54:08Z
> Yes pls share the app script!

I got you! notes are at the top of the script. Run `dryRun` first to see which drafts it will touch, then `fixDraftLinks`.

<details>
<summary>fix_draft_links.js (click to expand)</summary>

```javascript
/**
 * Draft Link Cleaner for Gmail
 *
 * Workaround for drafts created through the Claude Gmail connector, where every
 * link gets wrapped as https://www.google.com/url?q=<real link>&sa=D&...
 * (see github.com/anthropics/claude-code/issues/66010).
 *
 * It finds every draft with a wrapped link, puts the original link back,
 * and saves the draft. To, CC, BCC, subject and attachments are kept.
 * It never sends anything.
 *
 * HOW TO USE
 * 1. Go to script.google.com > New project, delete the sample code,
 *    paste this whole file and save.
 * 2. Select `dryRun` in the function menu and click Run. Approve the Gmail
 *    permission prompt (it needs to read and update your drafts).
 *    The Execution log lists which drafts would change. Nothing is edited yet.
 * 3. If the list looks right, select `fixDraftLinks` and click Run.
 * 4. Optional: run `installAutoFix` once to clean drafts every 10 minutes
 *    automatically. Run `removeAutoFix` to turn that off.
 *
 * NOTES
 * - Run it before you start editing drafts by hand, or right before sending.
 * - Tested on new drafts with plain links and attachments. Not tested on
 *   reply drafts or drafts with inline images; run dryRun first and check one
 *   draft after fixing if you have those.

### prodan1234 2026-11-27T02:14:44Z
Seen through Oct 30: links in drafts, plain or HTML, and even a bare domain like "example.org", came back as expiring google.com/url redirects, and two emails I sent through the connector went out that way. Since Nov 2 I block connector sends and drafts that contain any link, so I haven't retested.


### alif-microorbit 2026-09-29T10:10:25Z
I cant add signature and same link issues 

### namanchitkara2 2026-10-05T21:56:33Z
Reproduced on Claude Code CLI (macOS) with the claude.ai Gmail connector, 6 Oct 2026, with a control case that narrows it to the connector's write path.

Inspected the stored `href` of each message in the Sent folder:

1. `send_message` with `htmlBody` `<a href="https://meet.google.com/xxx">` → href stored as `https://www.google.com/url?q=https://meet.google.com/xxx&source=gmail&ust=…&sa=E`
2. `create_draft` (htmlBody with explicit `<a href>`), then `send_message(draftId)` → same rewrite
3. Control: the identical plain-text body composed and sent in the Gmail web UI → href stays `https://meet.google.com/xxx`

The rewritten links have no `usg` signature, so recipients clicking them in Gmail l

### hannofichtner 2026-10-20T01:46:26Z
Same here, on the Claude desktop app (Code tab, macOS) with a personal gmail.com account (not Workspace), so this isn't limited to Windows or Workspace mailboxes.

It goes back further than September for me. I checked the 80 mails I sent from this account to an external business partner between 2026-08-18 and 2026-10-16. 9 contained links in my own text, and the 4 drafted via `create_draft` all went out with rewritten links:

- 2026-08-18, 08-21, 08-24: plain `body`. The recipient sees the full `https://www.google.com/url?q=…&source=gmail&ust=…&sa=E` string as the link text. I had to send a correction mail after one of them.
- 2026-10-01: draft recreated three times (plain `body`, then `body

### justfinethanku 2026-10-26T02:24:56Z
Same bug, reproduced Oct 25, 2026 with **`send_message`** (Claude Code desktop app, macOS, Google Workspace mailbox). I'm adding raw-message evidence that the rewrite happens on the connector's write path, plus a clean control.

**What I sent:** a message to myself with clean links, first as `body` only, then as `htmlBody` with explicit anchors (`<a href="https://example-site.org">https://example-site.org</a>`) plus a plain `body` alternative.

**What arrived:** every link in **both** MIME parts was rewritten to
`https://www.google.com/url?q=https://example-site.org&source=gmail&ust=1793067371034000&sa=E`
with no `usg` signature, so clicking lands on Google's **Redirect Notice** page. The `h

### dexterouschen 2026-11-20T14:16:38Z
Still reproducing on 2026-11-20 (Claude Code CLI, macOS, claude.ai Gmail connector, Google Workspace mailbox).

- `create_draft` with `body` (plain text) and with `htmlBody` (explicit `<a href>`): every URL, and bare domains, stored as `https://www.google.com/url?q=…&source=gmail&ust=…&sa=E`.
- Sent a test via `send_message` with a `draftId`: the raw sent message (`get_message` RAW) carries the same wrapped hrefs, with the draft's `ust` value, so recipients get them.
- Control: a mail composed in the Gmail web UI from the same account has clean hrefs in its raw message. Creating the draft through the connector with only recipients and an attachment, then pasting the body in the Gmail web UI,

### intention-craft 2026-11-20T22:45:21Z
Confirming this is still happening as of Nov 20, 2026 (Claude desktop, claude.ai Gmail connector). Every link in a create_draft htmlBody, signature links included, is stored and sent as google.com/url?...&source=gmail&ust=...&sa=E. Opened outside Gmail, recipients land on Google's "Redirect Notice" page. A prospect email of mine went out this way today.

Same content created from my own Apps Script via the Gmail API (Gmail.Users.Drafts.create with a raw MIME message) keeps every link intact, so the rewrite is happening in the connector's write path, not in Gmail itself.

What I tested, all read back through the Gmail API afterward:
- Connector create_draft (`htmlBody` with `<a href>` + plain

### Suite-Ben-McEachen 2026-11-24T00:38:38Z
Adding a reproduction from 2026-11-24 (UTC). Same result from the claude.ai Gmail connector in a claude.ai project chat and in a Claude Code on the web session.

Steps: `create_draft` with no recipient and a plain-text `body` containing `https://example.com/test-link`.

Stored result (read back with `get_draft` RAW, and confirmed by opening the draft in Gmail on the web and copying the link):
`https://www.google.com/url?q=https://example.com/test-link&source=gmail&ust=<16 digits>&sa=E`

Also rewritten:
- `htmlBody` with `<a href="https://example.com/test-link">text</a>`: href wrapped
- `htmlBody` anchor whose visible text is the URL: href wrapped, text left as typed
- a bare domain with no s
