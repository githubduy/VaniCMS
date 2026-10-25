// Filtered HTML: a block may hold HTML that the owner wrote. Save keeps only the tags and attributes of the policy
// below, so a script, an event handler or a javascript: link never reaches a page. Rendering filters again, so
// a value stored before the policy changed is filtered too.
package blocks

import (
	"html"

	"github.com/microcosm-cc/bluemonday"
)

// htmlPolicy lists what a filtered HTML block may use: text marks, lists, headings, quotes, code and links whose
// address is http, https, mailto or a path of this site.
var htmlPolicy = func() *bluemonday.Policy {
	p := bluemonday.NewPolicy()
	p.AllowElements("p", "br", "strong", "em", "b", "i", "u", "ul", "ol", "li", "h2", "h3", "h4", "blockquote", "code", "pre")
	p.AllowAttrs("href").OnElements("a")
	p.AllowElements("a")
	p.AllowStandardURLs()
	return p
}()

// strictPolicy removes every tag and keeps the text.
var strictPolicy = bluemonday.StrictPolicy()

// filterHTML keeps the allowed parts of some HTML and drops the rest.
func filterHTML(s string) string {
	return htmlPolicy.Sanitize(s)
}

// plainText is the text of some HTML, without tags, for the Markdown and search readers.
func plainText(s string) string {
	return html.UnescapeString(strictPolicy.Sanitize(s))
}
