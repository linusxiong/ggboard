package settings

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/linusxiong/ggboard/internal/model"
)

// The appearance group: look of the site and content of the landing page (docs/BRANDING.md).

// Values of logo_display.
const (
	LogoIconText = "icon_text" // a square mark next to the site name
	LogoImage    = "image"     // the image alone (a word mark)
)

// DefaultAccent is the accent the stylesheet has without data-accent on <html>.
const DefaultAccent = "blue"

// landingSections are the sections under the landing hero, in their default order.
var landingSections = []string{"features", "routing", "plans", "steps", "clients", "faq", "cta"}

// LandingLocales are the locales landing_content may have texts for.
var LandingLocales = []string{"zh-CN", "en"}

// featureIcons are the icons a landing feature can have; the first is used when none is given.
var featureIcons = []string{
	"sparkles", "shield", "route", "devices", "bolt", "globe", "lock", "gauge", "server", "support", "wallet", "play",
}

// LandingContent is the value of landing_content: the administrator's texts per locale. A locale without texts has no
// entry.
type LandingContent map[string]LandingText

// LandingText are the texts of one locale; "" and an empty list mean the built-in ones.
type LandingText struct {
	Eyebrow       string           `json:"eyebrow,omitempty"`
	Title         string           `json:"title,omitempty"`
	Highlight     string           `json:"highlight,omitempty"`
	Subtitle      string           `json:"subtitle,omitempty"`
	CTAPrimary    string           `json:"cta_primary,omitempty"`
	CTASecondary  string           `json:"cta_secondary,omitempty"`
	FeaturesTitle string           `json:"features_title,omitempty"`
	Features      []LandingFeature `json:"features,omitempty"`
	PlansTitle    string           `json:"plans_title,omitempty"`
	PlansSubtitle string           `json:"plans_subtitle,omitempty"`
	FAQ           []LandingFAQ     `json:"faq,omitempty"`
	CTATitle      string           `json:"cta_title,omitempty"`
	CTABody       string           `json:"cta_body,omitempty"`
}

func (t LandingText) empty() bool {
	return t.Eyebrow+t.Title+t.Highlight+t.Subtitle+t.CTAPrimary+t.CTASecondary+t.FeaturesTitle+t.PlansTitle+
		t.PlansSubtitle+t.CTATitle+t.CTABody == "" && len(t.Features) == 0 && len(t.FAQ) == 0
}

// LandingFeature is one card of the features section.
type LandingFeature struct {
	Icon  string `json:"icon"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

// LandingFAQ is one question with its answer.
type LandingFAQ struct {
	Q string `json:"q"`
	A string `json:"a"`
}

// FooterLink is one link of the landing footer.
type FooterLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// LandingContent returns landing_content (never nil; do not change it).
func (s *Service) LandingContent() LandingContent {
	if v, ok := s.Get("landing_content").(LandingContent); ok && v != nil {
		return v
	}
	return LandingContent{}
}

// FooterLinks returns footer_links (never nil; do not change it).
func (s *Service) FooterLinks() []FooterLink {
	if v, ok := s.Get("footer_links").([]FooterLink); ok && v != nil {
		return v
	}
	return []FooterLink{}
}

// Limits of landing_content and footer_links.
const (
	maxFeatures    = 6
	maxFAQ         = 12
	maxFooterLinks = 8
	// maxLandingKiB bounds all texts together as stored. The limits per text allow more (long Chinese texts in both
	// languages), but the value column is a TEXT, which holds 64 KiB on MySQL.
	maxLandingKiB = 60
)

// add appends a message on one part of a value.
func (e FieldErrors) add(path, msg string) { e[path] = append(e[path], msg) }

// asJSON returns v as decoded JSON (map[string]any, []any, string, ...), also when a Go caller passed a typed value.
func asJSON(v any) (any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("must be valid JSON")
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("must be valid JSON")
	}
	return out, nil
}

// checkLandingContent validates landing_content and returns it as a LandingContent without its empty parts. Its
// errors name the part: "zh-CN.features.0.icon".
func checkLandingContent(v any) (any, error) {
	doc, err := asJSON(v)
	if err != nil {
		return nil, err
	}
	locales, ok := doc.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("must be an object")
	}
	errs := FieldErrors{}
	out := LandingContent{}
	for _, locale := range slices.Sorted(maps.Keys(locales)) {
		if !slices.Contains(LandingLocales, locale) {
			errs.add(locale, "unknown locale")
			continue
		}
		o := object{errs: errs, path: locale}
		if !o.from(locales[locale]) {
			continue
		}
		t := LandingText{
			Eyebrow:       o.line("eyebrow", 60),
			Title:         o.line("title", 80),
			Highlight:     o.line("highlight", 80),
			Subtitle:      o.text("subtitle", 300),
			CTAPrimary:    o.line("cta_primary", 80),
			CTASecondary:  o.line("cta_secondary", 80),
			FeaturesTitle: o.line("features_title", 80),
			PlansTitle:    o.line("plans_title", 80),
			PlansSubtitle: o.text("plans_subtitle", 300),
			CTATitle:      o.line("cta_title", 80),
			CTABody:       o.text("cta_body", 300),
		}
		for _, item := range o.list("features", maxFeatures) {
			f := LandingFeature{Icon: item.option("icon", featureIcons), Title: item.line("title", 80), Body: item.text("body", 300)}
			item.done()
			if f.Title == "" && f.Body == "" {
				continue // a row nobody filled in
			}
			item.require("title", f.Title)
			t.Features = append(t.Features, f)
		}
		for _, item := range o.list("faq", maxFAQ) {
			f := LandingFAQ{Q: item.line("q", 120), A: item.text("a", 1000)}
			item.done()
			if f.Q == "" && f.A == "" {
				continue
			}
			item.require("q", f.Q)
			item.require("a", f.A)
			t.FAQ = append(t.FAQ, f)
		}
		o.done()
		if !t.empty() {
			out[locale] = t
		}
	}
	if len(errs) > 0 {
		return nil, errs
	}
	if b, err := json.Marshal(out); err != nil || len(b) > maxLandingKiB<<10 {
		return nil, fmt.Errorf("the texts of all languages together must be at most %d KiB", maxLandingKiB)
	}
	return out, nil
}

// checkFooterLinks validates footer_links and returns it as a []FooterLink without empty rows.
func checkFooterLinks(v any) (any, error) {
	doc, err := asJSON(v)
	if err != nil {
		return nil, err
	}
	rows, ok := doc.([]any)
	if !ok && doc != nil {
		return nil, fmt.Errorf("must be an array")
	}
	if len(rows) > maxFooterLinks {
		return nil, fmt.Errorf("must be at most %d items", maxFooterLinks)
	}
	errs := FieldErrors{}
	out := []FooterLink{}
	for i, row := range rows {
		o := object{errs: errs, path: strconv.Itoa(i)}
		if !o.from(row) {
			continue
		}
		l := FooterLink{Label: o.line("label", 40), URL: o.line("url", maxURLLen)}
		o.done()
		if l.Label == "" && l.URL == "" {
			continue
		}
		o.require("label", l.Label)
		if o.require("url", l.URL) {
			u, ok := normalizeLink(l.URL)
			if !ok {
				errs.add(o.path+".url", "must be an http(s) or mailto: link")
			}
			l.URL = u
		}
		out = append(out, l)
	}
	if len(errs) > 0 {
		return nil, errs
	}
	return out, nil
}

// normalizeLink is NormalizeURL that also takes mailto:user@example.com (with an optional ?subject=...).
func normalizeLink(s string) (string, bool) {
	if len(s) < len("mailto:") || !strings.EqualFold(s[:len("mailto:")], "mailto:") {
		return NormalizeURL(s)
	}
	if strings.ContainsFunc(s, unicode.IsSpace) {
		return s, false
	}
	u, err := url.Parse(s)
	if err != nil {
		return s, false
	}
	to, err := url.PathUnescape(u.Opaque)
	return s, err == nil && ValidEmail(to)
}

// normalizeImage is the check of image settings (withImage): "", the path of an uploaded image, or a URL as
// NormalizeURL takes it.
func normalizeImage(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if _, _, ok := model.ParseSiteAssetPath(s); ok {
		return s, true
	}
	return NormalizeURL(s)
}

// cleanText trims s, turns every kind of line break into \n and refuses control characters (msg), and line breaks when
// it must be a single line.
func cleanText(s string, single bool) (out, msg string) {
	s = strings.TrimSpace(strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2028", "\n", "\u2029", "\n", "\u0085", "\n").Replace(s))
	if single && strings.Contains(s, "\n") {
		return "", "must be a single line"
	}
	if strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }) {
		return "", "must not contain control or invisible characters"
	}
	return s, ""
}

// object reads one JSON object with known fields and collects the problems of each under its path.
type object struct {
	errs FieldErrors
	path string
	vals map[string]any
	seen []string
}

func (o *object) from(v any) bool {
	if v == nil {
		return false
	}
	m, ok := v.(map[string]any)
	if !ok {
		o.errs.add(o.path, "must be an object")
	}
	o.vals = m
	return ok
}

func (o *object) take(field string) any {
	o.seen = append(o.seen, field)
	return o.vals[field]
}

func (o *object) string(field string, limit int, single bool) string {
	v := o.take(field)
	if v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		o.errs.add(o.path+"."+field, "must be a string")
		return ""
	}
	s, msg := cleanText(s, single)
	switch {
	case msg != "":
		o.errs.add(o.path+"."+field, msg)
	case utf8.RuneCountInString(s) > limit:
		o.errs.add(o.path+"."+field, fmt.Sprintf("must be at most %d characters", limit))
	}
	return s
}

func (o *object) line(field string, limit int) string { return o.string(field, limit, true) }
func (o *object) text(field string, limit int) string { return o.string(field, limit, false) }

// option returns one of opts, the first when the field is empty.
func (o *object) option(field string, opts []string) string {
	s := o.line(field, 40)
	if s == "" {
		return opts[0]
	}
	if !slices.Contains(opts, s) {
		o.errs.add(o.path+"."+field, fmt.Sprintf("must be one of: %s", strings.Join(opts, ", ")))
	}
	return s
}

func (o *object) list(field string, limit int) []*object {
	v := o.take(field)
	if v == nil {
		return nil
	}
	path := o.path + "." + field
	rows, ok := v.([]any)
	if !ok {
		o.errs.add(path, "must be an array")
		return nil
	}
	if len(rows) > limit {
		o.errs.add(path, fmt.Sprintf("must be at most %d items", limit))
		return nil
	}
	out := make([]*object, 0, len(rows))
	for i, row := range rows {
		item := &object{errs: o.errs, path: path + "." + strconv.Itoa(i)}
		if item.from(row) {
			out = append(out, item)
		}
	}
	return out
}

// require reports whether v, the cleaned value of field, is not empty, and says so in the errors otherwise. A field
// that already has a problem gets no second message.
func (o *object) require(field, v string) bool {
	path := o.path + "." + field
	if len(o.errs[path]) > 0 {
		return false
	}
	if v == "" {
		o.errs.add(path, "is required")
	}
	return v != ""
}

// done reports the fields nobody asked for.
func (o *object) done() {
	for _, k := range slices.Sorted(maps.Keys(o.vals)) {
		if !slices.Contains(o.seen, k) {
			o.errs.add(o.path+"."+k, "unknown field")
		}
	}
}

// claimAssets checks, in the transaction that saves next, that every uploaded image it refers to exists, and marks the
// image as used now. The row lock and the new date keep the cleanup of a concurrent upload (siteasset.Store.Save) from
// deleting an image between this check and the commit.
func claimAssets(tx *gorm.DB, next map[string]any, now time.Time) error {
	errs := FieldErrors{}
	for _, k := range slices.Sorted(maps.Keys(next)) {
		p, _ := next[k].(string)
		hash, ext, ok := model.ParseSiteAssetPath(p)
		if !defIndex[k].Image || !ok {
			continue
		}
		var found []model.SiteAsset
		if err := tx.Clauses(clause.Locking{Strength: clause.LockingStrengthUpdate}).Select("hash", "ext").
			Where("hash = ?", hash).Limit(1).Find(&found).Error; err != nil {
			return err
		}
		if len(found) == 0 || found[0].Ext != ext {
			errs.add(k, "the uploaded image does not exist, upload it again")
			continue
		}
		if err := tx.Model(&model.SiteAsset{}).Where("hash = ?", hash).UpdateColumn("used_at", now).Error; err != nil {
			return err
		}
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}

// ImageKeys are the settings whose value can be the path of an uploaded image.
func ImageKeys() []string {
	var out []string
	for _, d := range defs {
		if d.Image {
			out = append(out, d.Key)
		}
	}
	return out
}
