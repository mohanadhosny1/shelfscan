package internal

import (
	"errors"
	"testing"
	"time"
)

// Cut-down pages with the same structure as real ones. The first has a new and
// a used offer, with the used one listed first to prove they aren't mixed up.
const amazonPage = `<html><head><link rel="canonical" href="https://www.amazon.com/Samsung/dp/B0BHJJ9Y77"/></head><body>
<div id="wayfinding-breadcrumbs_feature_div"><ul><li><a>Electronics</a></li><li>›</li><li><a>SSDs</a></li></ul></div>
<span id="productTitle"> Samsung SSD </span><div class="dp-title-differentiators"><span> NVMe </span></div>
<span id="acrPopover" title="4.7 out of 5 stars"></span><span id="acrCustomerReviewText">(13,858)</span>
<div id="apex_desktop_usedAccordionRow"><span class="priceToPay a-price"><span class="a-offscreen">$349.36</span></span></div>
<div id="apex_desktop_newAccordionRow">
 <span class="priceToPay a-price"><span class="a-offscreen"> </span><span aria-hidden="true"><span>$</span><span>1,379<span>.</span></span><span>74</span></span></span>
 <span class="basisPrice">List Price: <span class="a-price"><span class="a-offscreen">$1,639.99</span></span></span></div>
<div id="buybox"><div id="buyBoxAccordion">
<div id="usedAccordionRow"><div class="accordion-caption">Used - Very Good</div><input id="merchantID" value="X"><div id="availability">Only 4 left in stock</div></div>
<div id="newAccordionRow_0" class="a-accordion-active"><div class="accordion-caption">Buy New</div>
 <input id="ASIN" value="B0BHJJ9Y77"><input id="merchantID" value="ATVPDKIKX0DER">
 <div id="deliveryBlockMessage"><span data-csa-c-delivery-price="FREE" data-csa-c-delivery-condition="">FREE delivery</span></div>
 <div id="availability"><span class="primary-availability-message"> In Stock </span></div>
 <div id="merchantInfoFeature_feature_div"><div class="offer-display-feature-label">Shipper / Seller</div><span class="offer-display-feature-text-message">Amazon.com</span></div>
 <div id="returnsInfoFeature_feature_div"><span class="offer-display-feature-text-message">30-day refund/replacement</span></div>
</div></div></div>
<div id="feature-bullets"><ul><li>Fast &amp; cool</li><li>Reliable</li></ul></div>
<div id="productDescription"><p>Great drive.</p></div>
<div id="aplus_feature_div"><h2>From the manufacturer</h2><p>Go faster.</p><div class="module-comparison-table">Other drive $99</div></div>
<div id="prodDetails"><div class="a-expander-container"><span class="a-expander-prompt">Item details</span><table class="prodDetTable">
 <tr><td>Brand</td><td>Samsung</td></tr><tr><td>UPC</td><td>887276657011 887276657012</td></tr>
 <tr><th>Best Sellers Rank</th><td><ul><li>#1,204 in <a>Electronics</a> (See Top 100)</li><li>#1 in <a>SSDs</a></li></ul></td></tr></table></div></div>
<a aria-label="5 stars represent 89% of ratings"></a><a aria-label="1 star represents 3% of ratings"></a>
<div data-testid="overall-summary">Customers like it.</div>
<script>var data = {'colorImages': { 'initial': A.$.parseJSON('[{"hiRes":"https://i/big.jpg","large":"https://i/a.jpg","altText":"it\'s \\"fast\\""},{"hiRes":null,"large":"https://i/b.jpg"}]')}, 'x': 1};
var t = {"dimensionValuesDisplayData" : {"B0BHJJ9Y77":["990","2TB"],"B0BHJF2VRN":["990","1TB"]}, "deleted": 0,};</script></body></html>`

func TestParseAmazon(t *testing.T) {
	p, err := ParseAmazon([]byte(amazonPage))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "ID", p.ID, "B0BHJJ9Y77")
	check(t, "URL", p.URL, "https://www.amazon.com/Samsung/dp/B0BHJJ9Y77")
	check(t, "Title", p.Title, "Samsung SSD | NVMe")
	check(t, "Brand", p.Brand, "Samsung")
	check(t, "UPC", p.UPC, "887276657011")
	check(t, "Condition", p.Condition, ConditionNew)
	check(t, "Price", p.Price, Price{Currency: "USD", Current: 1379.74, Original: 1639.99, Discount: 260.25})
	check(t, "Availability", p.Availability, Availability{InStock: true, FreeShipping: true})
	check(t, "Seller", p.Seller, Seller{ID: "ATVPDKIKX0DER", Name: "Amazon.com", ShippedByStore: true})
	check(t, "RefundDays", p.Returns.RefundDays, 30)
	check(t, "Highlights", len(p.Highlights), 2)
	check(t, "Highlight", p.Highlights[0], "Fast & cool")
	check(t, "Description", p.Description, "Great drive.")
	check(t, "Overview", p.Overview, "Go faster.")
	check(t, "BestSeller", p.BestSeller, BestSeller{Rank: 1204, Category: "Electronics"})
	check(t, "Categories", len(p.Categories), 2)
	check(t, "Images", len(p.Images), 2)
	check(t, "Image", p.Images[0], Image{URL: "https://i/a.jpg", OriginalURL: "https://i/big.jpg"})
	check(t, "Variants", len(p.Variants), 2)
	check(t, "Variant", p.Variants[1], Variant{ID: "B0BHJJ9Y77", Name: "990 / 2TB", URL: "https://www.amazon.com/dp/B0BHJJ9Y77", Selected: true})
	check(t, "Rating", p.Reviews.Rating, 4.7)
	check(t, "RatingCount", p.Reviews.RatingCount, 13858)
	check(t, "5 stars", p.Reviews.StarPercents[5], 89)
	check(t, "1 star", p.Reviews.StarPercents[1], 3)
	check(t, "Summary", p.Reviews.Summary, "Customers like it.")
}

func TestParseAmazonBook(t *testing.T) {
	p, err := ParseAmazon([]byte(`<span id="productTitle">Go Book</span><input id="ASIN" value="0134190440">
<div id="buyBoxAccordion"><div id="newAccordionRow_0" class="a-accordion-active"><div class="accordion-caption">Buy New</div>
<span class="priceToPay a-price"><span class="a-offscreen">$29.01</span></span><span class="basisPrice"><span class="a-price"><span class="a-offscreen">$49.99</span></span></span>
<input id="merchantID" value="SELLER1"><div id="merchantInfoFeature_feature_div"><span class="offer-display-feature-text-message">KRF Crown</span></div>
<div id="deliveryBlockMessage"><span data-csa-c-delivery-price="FREE" data-csa-c-delivery-condition="on orders over $35"></span></div>
<div id="availability">Only 2 left in stock - order soon.</div></div></div>
<div id="bookDescription_feature_div"><p>About Go.</p></div>
<div id="detailBullets_feature_div"><ul><li><span class="a-list-item"><span class="a-text-bold">Publisher &rlm; : &lrm;</span><span>Addison-Wesley</span></span></li></ul></div>`))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "Price", p.Price, Price{Currency: "USD", Current: 29.01, Original: 49.99, Discount: 20.98})
	check(t, "Seller", p.Seller, Seller{ID: "SELLER1", Name: "KRF Crown", ThirdParty: true})
	check(t, "Availability", p.Availability, Availability{InStock: true, Quantity: 2})
	check(t, "Description", p.Description, "About Go.")
	publisher, _ := p.Spec("Publisher")
	check(t, "Publisher", publisher, "Addison-Wesley")
}

func TestParseAmazonUnavailable(t *testing.T) {
	p, err := ParseAmazon([]byte(`<span id="productTitle">Old thing</span><input id="ASIN" value="B000000000">
<div id="buybox"><div id="availability"><span class="primary-availability-message">Currently unavailable.</span></div></div>`))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "Availability", p.Availability, Availability{})
	check(t, "Price", p.Price, Price{Currency: "USD"})
	check(t, "Condition", p.Condition, ConditionUnknown)
}

func TestParseAmazonNoProduct(t *testing.T) {
	if _, err := ParseAmazon([]byte(`<form action="/errors/validateCaptcha"></form>`)); !errors.Is(err, ErrNoProduct) {
		t.Errorf("error = %v, want ErrNoProduct", err)
	}
}

func TestParseAmazonEG(t *testing.T) {
	p, err := ParseAmazonEG([]byte(`<span id="productTitle">Bookcase</span>
<div id="corePriceDisplay_desktop_feature_div"><span class="priceToPay a-price"><span class="a-offscreen"> </span><span aria-hidden="true"><span class="a-price-symbol">EGP</span><span>1,700<span>.</span></span><span>50</span></span></span></div>
<div id="buybox"><input id="ASIN" value="B0FPFRNMQP"><input id="merchantID" value="A3698CBZRRR4RU">
<div id="deliveryBlockMessage"><span data-csa-c-delivery-price="EGP26" data-csa-c-delivery-condition="">EGP26 delivery</span></div>
<div id="availability">Usually ships within 4 to 5 days</div><input id="add-to-cart-button">
<div id="fulfillerInfoFeature_feature_div"><span class="offer-display-feature-text-message">Amazon.eg</span></div>
<div id="merchantInfoFeature_feature_div"><span class="offer-display-feature-text-message">Modern home</span></div></div>
<div data-hook="review"><span class="a-profile-name">Reader</span><i data-hook="review-star-rating"><span>1 out of 5 stars</span></i>
<h5 data-hook="reviewTitle">خشب سيئ</h5><span data-hook="review-date">Reviewed in Egypt on 11 November 2026</span><span data-hook="avp-badge">Verified Purchase</span>
<div data-hook="reviewText">Brief content visible<div data-hook="reviewRichContentContainer"><p>خامات سيئة</p></div></div><div data-hook="helpfulVoteButton" data-asin="B0OTHER000"></div></div>
<script>{"dimensionValuesDisplayData" : {"B0FPFRNMQP":["Oak"]}}</script>`))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "Store", p.Store, StoreAmazonEG)
	check(t, "URL", p.URL, "https://www.amazon.eg/-/en/dp/B0FPFRNMQP")
	check(t, "Variant URL", p.Variants[0].URL, "https://www.amazon.eg/-/en/dp/B0FPFRNMQP")
	check(t, "Price", p.Price, Price{Currency: "EGP", Current: 1700.5, Original: 1700.5})
	check(t, "Availability", p.Availability, Availability{InStock: true, ShippingCost: 26})
	check(t, "Seller", p.Seller, Seller{ID: "A3698CBZRRR4RU", Name: "Modern home", ThirdParty: true, ShippedByStore: true})
	if len(p.Reviews.Items) != 1 {
		t.Fatalf("got %d reviews, want 1", len(p.Reviews.Items))
	}
	check(t, "Review", p.Reviews.Items[0], Review{ProductID: "B0OTHER000", Rating: 1, Title: "خشب سيئ", Body: "خامات سيئة",
		Author: "Reader", Date: time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC), Verified: true})
}

func TestAmazonReviewDateUS(t *testing.T) {
	got := amazonReviewDate("Reviewed in the United States on January 2, 2026")
	check(t, "date", got, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC))
}

func TestAmazonJSONPrice(t *testing.T) {
	const twoOffers = `{"desktop_buybox_group_1":[{"offerListingId":"used%2B1","priceAmount":349.36,"currencySymbol":"EGP"},{"offerListingId":"new%2B1","priceAmount":379.74,"currencySymbol":"EGP"}]}`
	const oneOffer = `{"desktop_buybox_group_1":[{"offerListingId":"new%2B1","priceAmount":379.74,"currencySymbol":"EGP"}]}`
	for _, tc := range []struct {
		name, json, offerID string
		current             float64
		currency            string
	}{
		{"picks the selected offer", twoOffers, "new%2B1", 379.74, "EGP"},
		{"single offer without an ID", oneOffer, "", 379.74, "EGP"},
		{"several offers without an ID", twoOffers, "", 400, "USD"},
		{"unknown offer", twoOffers, "other", 400, "USD"},
		{"broken JSON", `{"desktop`, "new%2B1", 400, "USD"},
		{"no JSON", "", "new%2B1", 400, "USD"},
	} {
		p, err := ParseAmazon([]byte(`<span id="productTitle">Drive</span><input id="ASIN" value="B0BHJJ9Y77">
<div class="aok-hidden twister-plus-buying-options-price-data">` + tc.json + `</div>
<div id="corePriceDisplay_desktop_feature_div"><span class="priceToPay a-price"><span class="a-offscreen">$400.00</span></span></div>
<div id="buybox"><input id="offerListingID" value="` + tc.offerID + `"></div>`))
		if err != nil {
			t.Fatal(err)
		}
		check(t, tc.name, p.Price, Price{Currency: tc.currency, Current: tc.current, Original: tc.current})
	}
}
