package internal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ErrNoProduct means the page loaded but holds no product, for example because
// the item is gone or the store served a challenge page.
var ErrNoProduct = errors.New("no product data in page")

// neweggState is the part of window.__initialState__ that we use.
type neweggState struct {
	Breadcrumbs []struct{ Name string }
	ItemDetail  *struct {
		Item                    string
		Model                   string
		ManufacturerPartsNumber string
		UPCCode                 string

		UnitCost                    float64
		FinalPrice                  float64
		LowestPrice30Days           float64
		PromotionScheduleExpiration string
		PromotionInfo               *struct{ DisplayPromotionText string }

		Instock             bool
		Qty                 int
		LimitQuantity       int
		ItemTagFlags        *struct{ FreeShipping int }
		ShipFromCountryName string
		BestSellingRanking  int

		Description struct {
			Title             string
			BulletDescription string
			UrlKeywords       string
		}
		Descriptiondetail string
		Intelligence      *struct{ Introduction string }
		ItemManufactory   *struct{ Manufactory string }
		Subcategory       *struct{ SubcategoryDescription string }

		Feature struct {
			IsNew, IsRefurbished, IsOpenBoxed, ShipByNewegg bool
		}
		Seller *struct {
			SellerId               string
			SellerName             string
			SellerRatingOneDecimal float64
			SellerReviewCount      int
		}
		Warranty *struct {
			WarrantyName, WarrantySummary                  string
			WarrantyDayParts, WarrantyDayLabor             int
			CustomerServicePhone, SupportEMail, SupportURL string
			Refundable                                     int
			RMARefundDay, RMAReplacementDay                string
			RestockingFeeRate                              float64
		}
		NewImage                  *struct{ ImageNameList, ImageName string }
		DetailSpecificationObject *struct {
			Groups []struct {
				GroupName  string
				Properties []struct{ Key, Value string }
			}
		}
		Review *struct {
			HumanRating      int
			RatingOneDecimal float64
		}
	}
	PropertyCollection *struct {
		PropertyGroups []struct {
			Properties []struct {
				Value       int
				Description string
			}
		}
		AvailableFullPaths []struct{ ItemNumber, UrlKeywords, Path string }
	}
	SyncLoadReviews *struct {
		SearchResult *struct {
			TotalRecordCount int
			ReivewFilter     *struct { // sic
				OverAllReviewBarInfo *struct {
					Rating1Count, Rating2Count, Rating3Count, Rating4Count, Rating5Count           int
					Rating1Percent, Rating2Percent, Rating3Percent, Rating4Percent, Rating5Percent int
				}
			}
			CustomerReviewList []struct {
				WebItemNumber, ItemDescription string
				Rating                         int
				Title, Comments, Pros, Cons    string
				DisplayName, InDate            string
				HasPurchased                   bool
				TotalConsented, TotalVoting    int
			}
		}
	}
}

var (
	neweggStateStart = regexp.MustCompile(`window\.__initialState__\s*=\s*`)
	neweggItemNumber = regexp.MustCompile(`^\d{2}-\d{3}-\d{3}$`)
	neweggOption     = regexp.MustCompile(`\d+`)
)

// ParseNewegg reads a newegg.com product page. It leaves FetchedAt unset.
func ParseNewegg(page []byte) (*Product, error) {
	loc := neweggStateStart.FindIndex(page)
	if loc == nil {
		return nil, ErrNoProduct
	}
	var st neweggState
	// A Decoder stops at the end of the object, ignoring the script after it.
	if err := json.NewDecoder(bytes.NewReader(page[loc[1]:])).Decode(&st); err != nil {
		return nil, fmt.Errorf("decode page data: %w", err)
	}
	d := st.ItemDetail
	if d == nil || d.Item == "" {
		return nil, ErrNoProduct
	}

	id := neweggID(d.Item)
	p := &Product{
		Store:      StoreNewegg,
		ID:         id,
		URL:        neweggURL(d.Description.UrlKeywords, id),
		Title:      cleanText(d.Description.Title),
		Model:      d.Model,
		PartNumber: d.ManufacturerPartsNumber,
		UPC:        d.UPCCode,
		Condition:  ConditionUnknown,
		Price: Price{
			Currency:   "USD", // newegg.com is the US store
			Current:    d.FinalPrice,
			Original:   max(d.UnitCost, d.FinalPrice),
			Low30Days:  d.LowestPrice30Days,
			SaleEndsAt: neweggTime(d.PromotionScheduleExpiration),
		},
		Availability: Availability{
			InStock:      d.Instock,
			Quantity:     d.Qty,
			FreeShipping: d.ItemTagFlags != nil && d.ItemTagFlags.FreeShipping > 0,
			ShipsFrom:    d.ShipFromCountryName,
		},
		// Newegg leaves the seller blank for items it sells itself.
		Seller:      Seller{Name: "Newegg", ShippedByStore: d.Feature.ShipByNewegg},
		Description: htmlText(d.Descriptiondetail),
	}
	p.Price.Discount = roundCents(p.Price.Original - p.Price.Current)

	switch {
	case d.Feature.IsOpenBoxed:
		p.Condition = ConditionOpenBox
	case d.Feature.IsRefurbished:
		p.Condition = ConditionRefurbished
	case d.Feature.IsNew:
		p.Condition = ConditionNew
	}
	if d.LimitQuantity < 99999 { // 99999 and up mean "no limit"
		p.Availability.OrderLimit = d.LimitQuantity
	}
	if d.PromotionInfo != nil {
		p.Price.Promotion = htmlText(d.PromotionInfo.DisplayPromotionText)
	}
	if d.Intelligence != nil {
		p.Overview = htmlText(d.Intelligence.Introduction)
	}
	if d.ItemManufactory != nil {
		p.Brand = d.ItemManufactory.Manufactory
	}
	if d.BestSellingRanking > 0 {
		p.BestSeller.Rank = d.BestSellingRanking
		if d.Subcategory != nil {
			p.BestSeller.Category = d.Subcategory.SubcategoryDescription
		}
	}
	if s := d.Seller; s != nil && s.SellerId != "" {
		p.Seller = Seller{
			ID:             s.SellerId,
			Name:           s.SellerName,
			Rating:         s.SellerRatingOneDecimal,
			ReviewCount:    s.SellerReviewCount,
			ThirdParty:     true,
			ShippedByStore: d.Feature.ShipByNewegg,
		}
	}
	if w := d.Warranty; w != nil {
		p.Warranty = Warranty{
			PartsDays:    w.WarrantyDayParts,
			LaborDays:    w.WarrantyDayLabor,
			SupportPhone: w.CustomerServicePhone,
			SupportEmail: w.SupportEMail,
			SupportURL:   w.SupportURL,
		}
		p.Returns = Returns{
			Refundable:      w.Refundable == 1,
			RefundDays:      atoi(w.RMARefundDay),
			ReplacementDays: atoi(w.RMAReplacementDay),
			RestockingFee:   w.RestockingFeeRate,
			PolicyName:      w.WarrantyName,
			PolicyText:      htmlText(w.WarrantySummary),
		}
	}
	for _, line := range strings.Split(d.Description.BulletDescription, "\n") {
		if line = cleanText(line); line != "" {
			p.Highlights = append(p.Highlights, line)
		}
	}
	if d.NewImage != nil {
		names := d.NewImage.ImageNameList
		if names == "" {
			names = d.NewImage.ImageName
		}
		for _, name := range strings.Split(names, ",") {
			if name = strings.TrimSpace(name); name != "" {
				p.Images = append(p.Images, Image{
					URL:         "https://c1.neweggimages.com/ProductImage/" + name,
					OriginalURL: "https://c1.neweggimages.com/ProductImageOriginal/" + name,
				})
			}
		}
	}
	if d.DetailSpecificationObject != nil {
		for _, g := range d.DetailSpecificationObject.Groups {
			group := SpecGroup{Name: cleanText(g.GroupName)}
			for _, s := range g.Properties {
				group.Specs = append(group.Specs, Spec{Name: cleanText(s.Key), Value: htmlText(s.Value)})
			}
			p.Specs = append(p.Specs, group)
		}
	}
	for _, b := range st.Breadcrumbs {
		p.Categories = append(p.Categories, b.Name)
	}
	p.Variants = neweggVariants(&st)
	p.Reviews = neweggReviews(&st)
	return p, nil
}

func neweggVariants(st *neweggState) []Variant {
	if st.PropertyCollection == nil {
		return nil
	}
	// Each option has a numeric value, and a variant's Path lists the values
	// that make it up.
	options := map[string]string{}
	for _, g := range st.PropertyCollection.PropertyGroups {
		for _, o := range g.Properties {
			options[strconv.Itoa(o.Value)] = cleanText(o.Description)
		}
	}
	var out []Variant
	for _, v := range st.PropertyCollection.AvailableFullPaths {
		var names []string
		for _, value := range neweggOption.FindAllString(v.Path, -1) {
			if name := options[value]; name != "" {
				names = append(names, name)
			}
		}
		id := neweggID(v.ItemNumber)
		out = append(out, Variant{
			ID:       id,
			Name:     strings.Join(names, " / "),
			URL:      neweggURL(v.UrlKeywords, id),
			Selected: v.ItemNumber == st.ItemDetail.Item,
		})
	}
	return out
}

func neweggReviews(st *neweggState) Reviews {
	var r Reviews
	if v := st.ItemDetail.Review; v != nil {
		r.Rating, r.RatingCount = v.RatingOneDecimal, v.HumanRating
	}
	if st.SyncLoadReviews == nil || st.SyncLoadReviews.SearchResult == nil {
		return r
	}
	res := st.SyncLoadReviews.SearchResult
	r.WrittenCount = res.TotalRecordCount
	if f := res.ReivewFilter; f != nil && f.OverAllReviewBarInfo != nil {
		b := f.OverAllReviewBarInfo
		r.Stars = map[int]int{1: b.Rating1Count, 2: b.Rating2Count, 3: b.Rating3Count, 4: b.Rating4Count, 5: b.Rating5Count}
		r.StarPercents = map[int]int{1: b.Rating1Percent, 2: b.Rating2Percent, 3: b.Rating3Percent, 4: b.Rating4Percent, 5: b.Rating5Percent}
	}
	for _, v := range res.CustomerReviewList {
		date, _ := time.Parse("2006-01-02T15:04:05", v.InDate) // zero if malformed
		r.Items = append(r.Items, Review{
			ProductID:    v.WebItemNumber,
			ProductTitle: cleanText(v.ItemDescription),
			Rating:       v.Rating,
			Title:        cleanText(v.Title),
			Body:         cleanText(v.Comments),
			Pros:         cleanText(v.Pros),
			Cons:         cleanText(v.Cons),
			Author:       cleanText(v.DisplayName),
			Date:         date,
			Verified:     v.HasPurchased,
			HelpfulVotes: v.TotalConsented,
			TotalVotes:   v.TotalVoting,
		})
	}
	return r
}

// neweggID turns an internal number (83-362-067) into the public one
// (N82E16883362067). Marketplace numbers (9SI...) are already public.
func neweggID(item string) string {
	if neweggItemNumber.MatchString(item) {
		return "N82E168" + strings.ReplaceAll(item, "-", "")
	}
	return item
}

func neweggURL(keywords, id string) string {
	if keywords == "" {
		return "https://www.newegg.com/p/" + id
	}
	return "https://www.newegg.com/" + keywords + "/p/" + id
}

// neweggTime returns nil for missing dates and Newegg's 1753/1970 placeholders.
func neweggTime(s string) *time.Time {
	t, err := time.Parse("2006-01-02 15:04:05-07:00", s)
	if err != nil || t.Year() <= 1970 {
		return nil
	}
	return &t
}
