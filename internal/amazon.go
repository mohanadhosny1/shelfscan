package internal

import (
	"bytes"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

// amazonSite holds what differs between Amazon's country sites.
type amazonSite struct {
	store      Store
	baseURL    string
	currency   string   // used when the page doesn't name one
	ownSellers []string // names Amazon itself sells under
}

var (
	amazonCom = amazonSite{StoreAmazon, "https://www.amazon.com", "USD", []string{"Amazon.com", "Amazon Resale"}}
	amazonEG  = amazonSite{StoreAmazonEG, "https://www.amazon.eg/-/en", "EGP", []string{"Amazon.eg", "Amazon Resale"}}
)

var (
	amazonRowIndex  = regexp.MustCompile(`_\d+$`)
	amazonOnlyLeft  = regexp.MustCompile(`(?i)only (\d+) left`)
	amazonDays      = regexp.MustCompile(`(?i)(\d+)[- ]days?\b`)
	amazonRank      = regexp.MustCompile(`#([\d,]+) in ([^#(\n]+)`)
	amazonRating    = regexp.MustCompile(`([\d.]+) out of 5`)
	amazonStarShare = regexp.MustCompile(`(\d) stars? represents? (\d+)%`)
	amazonImages    = regexp.MustCompile(`'colorImages':\s*\{\s*'initial':\s*`)
	amazonImageJSON = regexp.MustCompile(`(?s)^A\.\$\.parseJSON\('(.*?[^\\])'\)`)
	amazonVariants  = regexp.MustCompile(`"dimensionValuesDisplayData"\s*:\s*`)
	amazonBrand     = regexp.MustCompile(`^(?:Visit the (.+) Store|Brand: (.+))$`)
	amazonCurrency  = regexp.MustCompile(`^[A-Z]{3}$`)
	amazonNumber    = regexp.MustCompile(`\d[\d,]*(?:\.\d+)?`)
)

// ParseAmazon reads an amazon.com product page. It leaves FetchedAt unset.
//
// A page can hold several offers (new, used, ...). Price, seller, condition and
// availability all describe the one Amazon has preselected.
func ParseAmazon(page []byte) (*Product, error) { return parseAmazon(page, amazonCom) }

// ParseAmazonEG reads an English amazon.eg product page. See ParseAmazon.
func ParseAmazonEG(page []byte) (*Product, error) { return parseAmazon(page, amazonEG) }

func parseAmazon(page []byte, site amazonSite) (*Product, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(page))
	if err != nil {
		return nil, err
	}
	id := doc.Find("input#ASIN").First().AttrOr("value", "")
	title := selText(doc.Find("span#productTitle").First())
	if id == "" || title == "" {
		return nil, ErrNoProduct
	}
	// Newer layouts move the second half of the title into its own element.
	if rest := selText(doc.Find(".dp-title-differentiators").First()); rest != "" {
		title += " | " + rest
	}

	p := &Product{
		Store:       site.store,
		ID:          id,
		URL:         amazonURL(doc, id, site),
		Title:       title,
		Images:      amazonParseImages(doc, page),
		Description: selText(doc.Find("div#productDescription, #bookDescription_feature_div").First()),
		Overview:    amazonOverview(doc),
		Specs:       amazonSpecs(doc),
		Variants:    amazonParseVariants(page, id, site),
		Reviews:     amazonReviews(doc, id),
	}
	doc.Find("#feature-bullets li").Each(func(_ int, s *goquery.Selection) {
		if t := selText(s); t != "" && !s.HasClass("aok-hidden") {
			p.Highlights = append(p.Highlights, t)
		}
	})
	doc.Find("#wayfinding-breadcrumbs_feature_div li a").Each(func(_ int, s *goquery.Selection) {
		p.Categories = append(p.Categories, selText(s))
	})

	p.Brand = p.firstSpec("Brand", "Brand Name", "Manufacturer")
	if m := amazonBrand.FindStringSubmatch(selText(doc.Find("a#bylineInfo").First())); p.Brand == "" && m != nil {
		p.Brand = m[1] + m[2]
	}
	p.Model = p.firstSpec("Model Number", "Item model number", "Model Name")
	p.PartNumber = p.firstSpec("Mfr Part Number", "Manufacturer Part Number", "Part Number")
	if upcs := strings.Fields(p.firstSpec("UPC")); len(upcs) > 0 {
		p.UPC = upcs[0]
	}
	if m := amazonRank.FindStringSubmatch(p.firstSpec("Best Sellers Rank")); m != nil {
		p.BestSeller = BestSeller{Rank: int(parseNumber(m[1])), Category: strings.TrimSpace(m[2])}
	}

	amazonOffer(doc, p, site)
	return p, nil
}

// amazonOffer fills in everything that depends on the preselected offer.
func amazonOffer(doc *goquery.Document, p *Product, site amazonSite) {
	box := doc.Find("#buyBoxAccordion .a-accordion-active").First()
	prices := doc.Find("#corePriceDisplay_desktop_feature_div").First()
	caption := ""
	if box.Length() > 0 {
		// Row "newAccordionRow_0" has its price details in "apex_desktop_newAccordionRow".
		row := amazonRowIndex.ReplaceAllString(box.AttrOr("id", ""), "")
		// Books keep them inside the row itself.
		prices = doc.Find(`[id="apex_desktop_` + row + `"]`).First()
		if prices.Find(".priceToPay").Length() == 0 {
			prices = box
		}
		caption = selText(box.Find(".accordion-caption").First())
	} else {
		box = doc.Find("#buybox, #desktop_buybox").First()
		if box.Find("#usedOnlyBuybox").Length() > 0 {
			caption = "Used"
		}
	}

	// Prefer the page's JSON prices: they don't depend on how the price is displayed.
	current, symbol := amazonJSONPrice(doc, box.Find("input#offerListingID").First().AttrOr("value", ""))
	if current == 0 {
		current = amazonPrice(prices.Find(".priceToPay").First())
		symbol = selText(prices.Find(".a-price-symbol").First())
	}
	if current == 0 {
		current = amazonPrice(box.Find("#corePrice_feature_div .a-price").First())
	}
	currency := symbol // a code such as "EGP" on some sites, but "$" on others
	if !amazonCurrency.MatchString(currency) {
		currency = doc.Find("input[name=currencyOfPreference]").First().AttrOr("value", "")
	}
	if currency == "" {
		currency = site.currency
	}
	original := max(current, amazonPrice(prices.Find(".basisPrice .a-price").First()))
	if current == 0 {
		original = 0
	}
	p.Price = Price{
		Currency:  currency,
		Current:   current,
		Original:  original,
		Discount:  roundCents(original - current),
		Promotion: selText(prices.Find("#dealBadge_feature_div").First()),
	}

	stock := selText(box.Find("#availability .primary-availability-message").First())
	if stock == "" {
		stock = selText(box.Find("#availability").First())
	}
	lower := strings.ToLower(stock)
	p.Availability.InStock = !strings.Contains(lower, "unavailable") && !strings.Contains(lower, "out of stock") &&
		(strings.Contains(lower, "in stock") || box.Find("#add-to-cart-button").Length() > 0)
	if m := amazonOnlyLeft.FindStringSubmatch(stock); m != nil {
		p.Availability.Quantity = atoi(m[1])
	}
	delivery := box.Find("#deliveryBlockMessage [data-csa-c-delivery-price]").First()
	p.Availability.ShippingCost = parseNumber(delivery.AttrOr("data-csa-c-delivery-price", ""))
	p.Availability.FreeShipping = delivery.AttrOr("data-csa-c-delivery-price", "") == "FREE" &&
		delivery.AttrOr("data-csa-c-delivery-condition", "") == "" // e.g. "on orders over $35"

	const featureText = " .offer-display-feature-text-message"
	name := selText(box.Find("#merchantInfoFeature_feature_div" + featureText).First())
	if name == "" {
		name = selText(box.Find("#sellerProfileTriggerId").First())
	}
	sellerID := box.Find("input#merchantID").First().AttrOr("value", "")
	shipper := selText(box.Find("#fulfillerInfoFeature_feature_div" + featureText).First())
	if shipper == "" && strings.Contains(box.Find("#merchantInfoFeature_feature_div .offer-display-feature-label").First().Text(), "Shipper") {
		shipper = name // shown as one "Shipper / Seller" line
	}
	p.Seller = Seller{
		ID:             sellerID,
		Name:           name,
		ThirdParty:     name != "" && !slices.Contains(site.ownSellers, name),
		ShippedByStore: strings.HasPrefix(shipper, "Amazon"),
	}

	switch {
	case strings.HasPrefix(caption, "Used"):
		p.Condition = ConditionUsed
	case strings.Contains(p.Title, "(Renewed"):
		p.Condition = ConditionRefurbished
	case name != "":
		p.Condition = ConditionNew
	default:
		p.Condition = ConditionUnknown // nobody is selling it
	}

	if policy := selText(box.Find("#returnsInfoFeature_feature_div" + featureText).First()); policy != "" {
		l := strings.ToLower(policy)
		p.Returns.PolicyText = policy
		p.Returns.Refundable = !strings.Contains(l, "non-returnable") && !strings.Contains(l, "not returnable")
		if m := amazonDays.FindStringSubmatch(policy); m != nil && p.Returns.Refundable {
			p.Returns.RefundDays = atoi(m[1])
		}
	}
}

func amazonOverview(doc *goquery.Document) string {
	s := doc.Find("#aplus_feature_div").First().Clone()
	// Comparison tables describe other products; the rest is page controls.
	s.Find(`[class*="comparison"], [class*="carousel-goto"], button, .a-button, .a-offscreen`).Remove()
	text := selText(s)
	for _, heading := range []string{"From the manufacturer", "From the Publisher", "Product Description", "Product description"} {
		text = strings.TrimSpace(strings.TrimPrefix(text, heading))
	}
	return text
}

func amazonURL(doc *goquery.Document, id string, site amazonSite) string {
	link := doc.Find("link[rel=canonical]").First().AttrOr("href", "")
	if u, err := url.Parse(link); err == nil && u.IsAbs() && strings.HasSuffix(u.Path, "/dp/"+id) {
		return link
	}
	return site.baseURL + "/dp/" + id
}

// amazonJSONPrice finds an offer's price and currency symbol in the JSON that
// Amazon embeds for its own scripts, or returns 0 if it can't tell which is right.
func amazonJSONPrice(doc *goquery.Document, offerID string) (price float64, symbol string) {
	type offer struct {
		OfferListingID string
		PriceAmount    float64
		CurrencySymbol string
	}
	var groups map[string][]offer
	data := doc.Find(".twister-plus-buying-options-price-data").First().Text()
	if err := json.Unmarshal([]byte(data), &groups); err != nil {
		return 0, ""
	}
	var all []offer
	for _, offers := range groups {
		all = append(all, offers...)
	}
	for _, o := range all {
		if o.OfferListingID == offerID || (offerID == "" && len(all) == 1) {
			return o.PriceAmount, o.CurrencySymbol
		}
	}
	return 0, ""
}

// amazonPrice reads an .a-price element, whose screen-reader text is sometimes blank.
func amazonPrice(s *goquery.Selection) float64 {
	if n := parseNumber(s.Find(".a-offscreen").First().Text()); n > 0 {
		return n
	}
	return parseNumber(strings.Join(strings.Fields(s.Find("[aria-hidden=true]").First().Text()), ""))
}

func amazonSpecs(doc *goquery.Document) []SpecGroup {
	var groups []SpecGroup
	add := func(name string, rows *goquery.Selection, split func(*goquery.Selection) (string, string)) {
		g := SpecGroup{Name: name}
		rows.Each(func(_ int, row *goquery.Selection) {
			k, v := split(row)
			if k != "" && v != "" && k != "Customer Reviews" {
				g.Specs = append(g.Specs, Spec{Name: k, Value: v})
			}
		})
		if len(g.Specs) > 0 {
			groups = append(groups, g)
		}
	}
	doc.Find("#prodDetails table.prodDetTable").Each(func(_ int, t *goquery.Selection) {
		name := selText(t.Closest(".a-expander-container").Find(".a-expander-prompt").First())
		add(name, t.Find("tr"), func(row *goquery.Selection) (string, string) {
			cells := row.ChildrenFiltered("th, td") // the label can be either
			return selText(cells.First()), selText(cells.Last())
		})
	})
	// Some categories use a bullet list ("Publisher : ...") instead of tables.
	add("Product details", doc.Find("#detailBullets_feature_div li"), func(row *goquery.Selection) (string, string) {
		label := row.Find(".a-text-bold").First()
		k := selText(label)
		v := strings.TrimPrefix(selText(row), k)
		return strings.Trim(k, " :\u200e\u200f"), strings.Trim(v, " \n\u200e\u200f")
	})
	if len(groups) == 0 {
		add("Overview", doc.Find("#productOverview_feature_div tr"), func(row *goquery.Selection) (string, string) {
			return selText(row.Find("td").First()), selText(row.Find("td").Last())
		})
	}
	return groups
}

func (p *Product) firstSpec(names ...string) string {
	for _, n := range names {
		if v, ok := p.Spec(n); ok {
			return v
		}
	}
	return ""
}

func amazonParseImages(doc *goquery.Document, page []byte) []Image {
	var raw []struct{ HiRes, Large string }
	if loc := amazonImages.FindIndex(page); loc != nil {
		data := page[loc[1]:]
		if m := amazonImageJSON.FindSubmatch(data); m != nil {
			data = []byte(strings.NewReplacer(`\\`, `\`, `\'`, `'`).Replace(string(m[1]))) // JS string escapes
		}
		// On failure raw stays empty and the main image below is used.
		_ = json.NewDecoder(bytes.NewReader(data)).Decode(&raw)
	}
	var out []Image
	for _, r := range raw {
		if r.Large == "" {
			r.Large = r.HiRes
		}
		if r.Large != "" {
			out = append(out, Image{URL: r.Large, OriginalURL: r.HiRes})
		}
	}
	if len(out) == 0 {
		img := doc.Find("#landingImage").First()
		if src := img.AttrOr("data-old-hires", img.AttrOr("src", "")); src != "" {
			out = append(out, Image{URL: src})
		}
	}
	return out
}

func amazonParseVariants(page []byte, id string, site amazonSite) []Variant {
	loc := amazonVariants.FindIndex(page)
	if loc == nil {
		return nil
	}
	var byID map[string][]string
	if err := json.NewDecoder(bytes.NewReader(page[loc[1]:])).Decode(&byID); err != nil {
		return nil
	}
	var out []Variant
	for v, names := range byID {
		out = append(out, Variant{
			ID:       v,
			Name:     strings.Join(names, " / "),
			URL:      site.baseURL + "/dp/" + v,
			Selected: v == id,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func amazonReviews(doc *goquery.Document, id string) Reviews {
	r := Reviews{
		RatingCount: int(parseNumber(doc.Find("#acrCustomerReviewText").First().Text())),
		Summary:     selText(doc.Find(`[data-testid="overall-summary"], #product-summary p`).First()),
	}
	if m := amazonRating.FindStringSubmatch(doc.Find("#acrPopover").First().AttrOr("title", "")); m != nil {
		r.Rating = parseNumber(m[1])
	}
	doc.Find(`[aria-label*="represent"]`).Each(func(_ int, s *goquery.Selection) {
		if m := amazonStarShare.FindStringSubmatch(s.AttrOr("aria-label", "")); m != nil {
			if r.StarPercents == nil {
				r.StarPercents = map[int]int{}
			}
			r.StarPercents[atoi(m[1])] = atoi(m[2])
		}
	})
	// Many pages carry only the ratings, without any review text.
	doc.Find(`[data-hook="review"]`).Each(func(_ int, s *goquery.Selection) {
		hook := func(name string) *goquery.Selection { return s.Find(`[data-hook="` + name + `"]`).First() }
		rv := Review{
			ProductID: hook("helpfulVoteButton").AttrOr("data-asin", id),
			Title:     selText(hook("reviewTitle")),
			Body:      selText(hook("reviewRichContentContainer")),
			Author:    selText(s.Find(".a-profile-name").First()),
			Date:      amazonReviewDate(selText(hook("review-date"))),
			Verified:  hook("avp-badge").Length() > 0,
		}
		if m := amazonRating.FindStringSubmatch(hook("review-star-rating").Text()); m != nil {
			rv.Rating = int(parseNumber(m[1]))
		}
		r.Items = append(r.Items, rv)
	})
	return r
}

// amazonReviewDate reads "Reviewed in Egypt on 11 November 2026", or the US
// order "November 11, 2026". It returns the zero time for anything else.
func amazonReviewDate(s string) time.Time {
	_, date, _ := strings.Cut(s, " on ")
	for _, layout := range []string{"2 January 2006", "January 2, 2006"} {
		if t, err := time.Parse(layout, date); err == nil {
			return t
		}
	}
	return time.Time{}
}

// selText is the visible text of an element, one block per line.
func selText(s *goquery.Selection) string {
	h, err := s.Html()
	if err != nil {
		return ""
	}
	return htmlText(h)
}

// parseNumber returns the first number in s, or 0. It expects US formatting.
func parseNumber(s string) float64 {
	n, _ := strconv.ParseFloat(strings.ReplaceAll(amazonNumber.FindString(s), ",", ""), 64)
	return n
}
