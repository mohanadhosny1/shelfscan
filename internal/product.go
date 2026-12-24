// Package internal fetches store pages and turns them into one common Product.
package internal

import "time"

type Store string

const (
	StoreNewegg   Store = "newegg"
	StoreAmazon   Store = "amazon"    // amazon.com
	StoreAmazonEG Store = "amazon_eg" // amazon.eg; IDs are shared with amazon.com, prices and sellers aren't
)

type Condition string

const (
	ConditionUnknown     Condition = "unknown"
	ConditionNew         Condition = "new"
	ConditionRefurbished Condition = "refurbished"
	ConditionOpenBox     Condition = "open_box"
	ConditionUsed        Condition = "used"
)

// Product is everything known about one listing. A zero value (empty string,
// 0, nil) means the store didn't provide that field.
type Product struct {
	Store     Store     `json:"store"`
	ID        string    `json:"id"` // the store's own item number
	URL       string    `json:"url"`
	FetchedAt time.Time `json:"fetched_at"`

	Title      string    `json:"title"`
	Brand      string    `json:"brand,omitempty"`
	Model      string    `json:"model,omitempty"`
	PartNumber string    `json:"part_number,omitempty"` // manufacturer part number
	UPC        string    `json:"upc,omitempty"`         // use with PartNumber to match across stores
	Condition  Condition `json:"condition"`

	Price        Price        `json:"price"`
	Availability Availability `json:"availability"`
	Seller       Seller       `json:"seller"`
	Returns      Returns      `json:"returns"`
	Warranty     Warranty     `json:"warranty"`

	Images      []Image  `json:"images,omitempty"`
	Highlights  []string `json:"highlights,omitempty"`  // bullet points
	Description string   `json:"description,omitempty"` // plain text
	Overview    string   `json:"overview,omitempty"`    // manufacturer marketing section, plain text

	Specs      []SpecGroup `json:"specs,omitempty"`
	Variants   []Variant   `json:"variants,omitempty"` // includes this product
	Categories []string    `json:"categories,omitempty"`
	BestSeller BestSeller  `json:"best_seller"`
	Reviews    Reviews     `json:"reviews"`
}

type Price struct {
	Currency   string     `json:"currency"`
	Current    float64    `json:"current"`  // what you pay now, after any discount
	Original   float64    `json:"original"` // before the discount; equals Current when not on sale
	Discount   float64    `json:"discount"` // Original - Current
	Low30Days  float64    `json:"low_30_days,omitempty"`
	SaleEndsAt *time.Time `json:"sale_ends_at,omitempty"`
	Promotion  string     `json:"promotion,omitempty"`
}

type Availability struct {
	InStock      bool    `json:"in_stock"`
	Quantity     int     `json:"quantity,omitempty"`    // 0 means the store doesn't say
	OrderLimit   int     `json:"order_limit,omitempty"` // 0 means no known limit
	FreeShipping bool    `json:"free_shipping"`
	ShippingCost float64 `json:"shipping_cost,omitempty"` // in Price.Currency; 0 means free or unknown
	ShipsFrom    string  `json:"ships_from,omitempty"`
}

type Seller struct {
	ID             string  `json:"id,omitempty"`
	Name           string  `json:"name"`
	Rating         float64 `json:"rating,omitempty"`
	ReviewCount    int     `json:"review_count,omitempty"`
	ThirdParty     bool    `json:"third_party"`
	ShippedByStore bool    `json:"shipped_by_store"`
}

type Returns struct {
	Refundable      bool    `json:"refundable"`
	RefundDays      int     `json:"refund_days,omitempty"`
	ReplacementDays int     `json:"replacement_days,omitempty"`
	RestockingFee   float64 `json:"restocking_fee,omitempty"` // as reported by the store
	PolicyName      string  `json:"policy_name,omitempty"`
	PolicyText      string  `json:"policy_text,omitempty"`
}

type Warranty struct {
	PartsDays    int    `json:"parts_days,omitempty"`
	LaborDays    int    `json:"labor_days,omitempty"`
	SupportPhone string `json:"support_phone,omitempty"`
	SupportEmail string `json:"support_email,omitempty"`
	SupportURL   string `json:"support_url,omitempty"`
}

type Image struct {
	URL         string `json:"url"`
	OriginalURL string `json:"original_url,omitempty"` // full resolution, can be several MB
}

type SpecGroup struct {
	Name  string `json:"name"`
	Specs []Spec `json:"specs"`
}

type Spec struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Spec returns the first specification with the given name.
func (p *Product) Spec(name string) (string, bool) {
	for _, g := range p.Specs {
		for _, s := range g.Specs {
			if s.Name == name {
				return s.Value, true
			}
		}
	}
	return "", false
}

type Variant struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Selected bool   `json:"selected"` // this is the product that was fetched
}

type BestSeller struct {
	Rank     int    `json:"rank,omitempty"`
	Category string `json:"category,omitempty"`
}

type Reviews struct {
	Rating       float64     `json:"rating"`                  // average out of 5
	RatingCount  int         `json:"rating_count"`            // includes ratings without text
	WrittenCount int         `json:"written_count"`           // reviews with text
	Stars        map[int]int `json:"stars,omitempty"`         // number of ratings per star
	StarPercents map[int]int `json:"star_percents,omitempty"` // share of ratings per star
	Summary      string      `json:"summary,omitempty"`       // the store's AI-written summary
	Items        []Review    `json:"items,omitempty"`         // only those included in the page
}

// Review may be about a related product: stores pool reviews across variants.
// Check ProductID before treating it as feedback on this exact item.
type Review struct {
	ProductID    string    `json:"product_id"`
	ProductTitle string    `json:"product_title,omitempty"`
	Rating       int       `json:"rating"`
	Title        string    `json:"title,omitempty"`
	Body         string    `json:"body,omitempty"`
	Pros         string    `json:"pros,omitempty"`
	Cons         string    `json:"cons,omitempty"`
	Author       string    `json:"author,omitempty"`
	Date         time.Time `json:"date"` // the store gives no time zone; stored as UTC
	Verified     bool      `json:"verified"`
	HelpfulVotes int       `json:"helpful_votes"`
	TotalVotes   int       `json:"total_votes"`
}
