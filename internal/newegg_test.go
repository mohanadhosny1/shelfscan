package internal

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A cut-down page with the same shape as a real one.
const neweggPage = `<html><script>window.__initialState__ = {
"Breadcrumbs":[{"Name":"Computer Systems"},{"Name":"Gaming Desktop PC"}],
"ItemDetail":{"Item":"83-362-067","Model":"C1","ManufacturerPartsNumber":"C1A57N56T1","UPCCode":"810196631380",
 "UnitCost":2199.99,"FinalPrice":1899.99,"LowestPrice30Days":1786.94,
 "PromotionScheduleExpiration":"2026-12-25 23:59:59.000-08:00",
 "Instock":true,"Qty":433,"LimitQuantity":10,"ItemTagFlags":{"FreeShipping":1},"BestSellingRanking":12,
 "Subcategory":{"SubcategoryDescription":"Gaming Desktop PC"},
 "Description":{"Title":"ABS PC","UrlKeywords":"abs-u7","BulletDescription":"CPU: Intel\r\n\r\nRAM: 32GB"},
 "Descriptiondetail":"<style>p{}</style><h3>About</h3><p>Fast &amp; quiet,\n under 5 < 6 dB</p>",
 "ItemManufactory":{"Manufactory":"ABS"},
 "Feature":{"IsNew":true,"ShipByNewegg":true},
 "Seller":{"SellerId":"","SellerName":null,"SellerRatingOneDecimal":null,"SellerReviewCount":null},
 "Warranty":{"WarrantyDayParts":365,"Refundable":1,"RMARefundDay":"50","RMAReplacementDay":null},
 "NewImage":{"ImageNameList":"a.jpg,b.jpg","ImageName":"a.jpg"},
 "DetailSpecificationObject":{"Groups":[{"GroupName":"Quick Info","Properties":[{"Key":"Type","Value":"Gaming &amp; <a href=x>Fun</a>"}]}]},
 "Review":{"HumanRating":156,"RatingOneDecimal":4.3}},
"PropertyCollection":{"PropertyGroups":[{"Properties":[{"Value":10006,"Description":"i7"},{"Value":10002,"Description":"Ultra 7"}]}],
 "AvailableFullPaths":[{"ItemNumber":"83-360-953","UrlKeywords":"abs-i7","Path":"10006"},{"ItemNumber":"83-362-067","UrlKeywords":"abs-u7","Path":"10002"}]},
"SyncLoadReviews":{"SearchResult":{"TotalRecordCount":76,"ReivewFilter":{"OverAllReviewBarInfo":{"Rating5Count":105,"Rating1Count":17}},
 "CustomerReviewList":[{"WebItemNumber":"N82E16883360437","Rating":5,"Title":"Good","InDate":"2024-03-08T10:37:19.45","HasPurchased":true}]}}
};(function(){})()</script></html>`

func check[T comparable](t *testing.T, name string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %v, want %v", name, got, want)
	}
}

func TestParseNewegg(t *testing.T) {
	p, err := ParseNewegg([]byte(neweggPage))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "ID", p.ID, "N82E16883362067")
	check(t, "URL", p.URL, "https://www.newegg.com/abs-u7/p/N82E16883362067")
	check(t, "UPC", p.UPC, "810196631380")
	check(t, "Condition", p.Condition, ConditionNew)
	check(t, "Current", p.Price.Current, 1899.99)
	check(t, "Original", p.Price.Original, 2199.99)
	check(t, "Discount", p.Price.Discount, 300)
	if p.Price.SaleEndsAt == nil {
		t.Fatal("SaleEndsAt is nil")
	}
	check(t, "SaleEndsAt", p.Price.SaleEndsAt.UTC(), time.Date(2026, 12, 26, 7, 59, 59, 0, time.UTC))
	check(t, "Availability", p.Availability, Availability{InStock: true, Quantity: 433, OrderLimit: 10, FreeShipping: true})
	check(t, "Seller", p.Seller, Seller{Name: "Newegg", ShippedByStore: true})
	check(t, "RefundDays", p.Returns.RefundDays, 50)
	check(t, "Highlights", len(p.Highlights), 2)
	check(t, "Description", p.Description, "About\nFast & quiet, under 5 < 6 dB")
	check(t, "Images", len(p.Images), 2)
	check(t, "Image URL", p.Images[1].URL, "https://c1.neweggimages.com/ProductImage/b.jpg")
	spec, _ := p.Spec("Type")
	check(t, "Spec", spec, "Gaming & Fun")
	check(t, "Variants", len(p.Variants), 2)
	check(t, "Variant", p.Variants[1], Variant{ID: "N82E16883362067", Name: "Ultra 7", URL: "https://www.newegg.com/abs-u7/p/N82E16883362067", Selected: true})
	check(t, "Rating", p.Reviews.Rating, 4.3)
	check(t, "Counts", [2]int{p.Reviews.RatingCount, p.Reviews.WrittenCount}, [2]int{156, 76})
	check(t, "Review product", p.Reviews.Items[0].ProductID, "N82E16883360437")
	check(t, "Review year", p.Reviews.Items[0].Date.Year(), 2024)
}

func TestParseNeweggMarketplace(t *testing.T) {
	p, err := ParseNewegg([]byte(`window.__initialState__ = {"ItemDetail":{"Item":"9SIC545KWJ7010","UnitCost":100,"FinalPrice":100,
"PromotionScheduleExpiration":null,"LimitQuantity":999999,"Feature":{"IsRefurbished":true},
"Seller":{"SellerId":"C545","SellerName":"AOACE","SellerRatingOneDecimal":4.7,"SellerReviewCount":219}}}`))
	if err != nil {
		t.Fatal(err)
	}
	check(t, "ID", p.ID, "9SIC545KWJ7010")
	check(t, "Condition", p.Condition, ConditionRefurbished)
	check(t, "Discount", p.Price.Discount, 0)
	check(t, "SaleEndsAt", p.Price.SaleEndsAt == nil, true)
	check(t, "OrderLimit", p.Availability.OrderLimit, 0)
	check(t, "Seller", p.Seller, Seller{ID: "C545", Name: "AOACE", Rating: 4.7, ReviewCount: 219, ThirdParty: true})
}

func TestNoProduct(t *testing.T) {
	for _, page := range []string{"<html>Are you a human?</html>", `window.__initialState__ = {"ItemDetail":null}`} {
		if _, err := ParseNewegg([]byte(page)); !errors.Is(err, ErrNoProduct) {
			t.Errorf("ParseNewegg(%q) error = %v, want ErrNoProduct", page, err)
		}
	}
}

func TestFetchUnsupportedStore(t *testing.T) {
	c, err := NewClient(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Fetch(context.Background(), "https://www.example.com/p/1"); !errors.Is(err, ErrUnsupportedStore) {
		t.Errorf("error = %v, want ErrUnsupportedStore", err)
	}
}
