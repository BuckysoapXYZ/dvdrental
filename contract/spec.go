package contract

import (
	"time"
)

type Active bool
type ActorID int32
type AddedAt time.Time
type Address2 string
type AddressID int32
type AddressAddress string
type Amount float64
type Body string
type CategoryID int32
type CityID int32
type CityCity string
type CountryID int32
type CountryCountry string
type CreateDate time.Time
type CreatedAt time.Time
type CustomerID int32
type Description string
type District string
type Email string
type FeeAdjustmentID int32
type FilmID int32
type FilmReviewID int32
type FirstName string
type Fulltext string
type HoldID int32
type HoldStatus string
type InventoryID int32
type LanguageID int32
type LanguageName string
type LastName string
type LastUpdate time.Time
type LateFeePerDay float64
type Length int16
type LostAfterExtraDays int16
type ManagerStaffID int32
type MaxBalance float64
type MaxOpenRentals int16
type Name string
type Password string
type PaymentDate time.Time
type PaymentID int32
type Phone string
type Picture string
type PlacedAt time.Time
type PostalCode string
type Rating string
type Reason string
type ReleaseYear int32
type RentalDate time.Time
type RentalDuration int16
type RentalID int32
type RentalRate float64
type ReplacementCost float64
type Retired bool
type ReturnDate time.Time
type SpecialFeatures string
type StaffID int32
type Stars int16
type StoreID int32
type StorePolicyID int32
type Title string
type Username string
type WatchlistID int32

type Spec interface {
	// Actor @ui: sidebar_icon="person"
	Actor() Actor
	// Address @ui: sidebar_icon="house"
	Address() Address
	// Category @ui: sidebar_icon="tags"
	Category() Category
	// City @ui: sidebar_icon="building"
	City() City
	// Country @ui: sidebar_icon="globe"
	Country() Country
	// Customer @ui: sidebar_icon="person-check"
	Customer() Customer
	// Film @ui: sidebar_icon="film"
	Film() Film
	// FilmActor @ui: sidebar_icon="person-video"
	FilmActor() FilmActor
	// FilmCategory @ui: sidebar_icon="bookmark"
	FilmCategory() FilmCategory
	// Inventory @ui: sidebar_icon="box-seam"
	Inventory() Inventory
	// Language @ui: sidebar_icon="translate"
	Language() Language
	// Payment @ui: sidebar_icon="credit-card"
	Payment() Payment
	// Rental @ui: sidebar_icon="calendar-check"
	Rental() Rental
	// Staff @ui: sidebar_icon="person-badge"
	Staff() Staff
	// Store @ui: sidebar_icon="shop"
	Store() Store

	// The rental company's own records (docs/PROMPT.md, Section 7).

	// Watchlist @ui: sidebar_icon="bookmark-star"
	Watchlist() Watchlist
	// FilmReview @ui: sidebar_icon="star-half"
	FilmReview() FilmReview
	// Hold @ui: sidebar_icon="hourglass-split"
	Hold() Hold
	// FeeAdjustment @ui: sidebar_icon="receipt-cutoff"
	FeeAdjustment() FeeAdjustment
	// StorePolicy @ui: sidebar_icon="sliders"
	StorePolicy() StorePolicy
}
type Actor interface {
	// ActorID @ui: column_name="ID"
	ActorID() ActorID
	FirstName() FirstName
	LastName() LastName
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Films(target Film, via FilmActor) []Film
}

type Address interface {
	// AddressID @ui: column_name="ID"
	AddressID() AddressID
	Address() AddressAddress
	Address2() *Address2
	// CityID @ui: column_name="City", column_display="{{.City.City}}"
	CityID() CityID
	District() District
	// PostalCode @ui: column_name="Zip Code"
	PostalCode() PostalCode
	// Phone @ui: column_format="phone"
	Phone() Phone
	// LastUpdate @ui: column_format="timestamp_ms", ordinal=-1
	LastUpdate() LastUpdate
	City(target City) City
	Customers(target Customer, via Customer) []Customer
}

type Category interface {
	// CategoryID @ui: column_name="ID"
	CategoryID() CategoryID
	Name() Name
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Films(target Film, via FilmCategory) []Film
}

type City interface {
	// CityID @ui: column_name="ID"
	CityID() CityID
	City() CityCity
	// CountryID @ui: column_name="Country", column_display="{{.Country}}"
	CountryID() CountryID
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Country(target Country) Country
}

type Country interface {
	// CountryID @ui: column_name="ID"
	CountryID() CountryID
	Country() CountryCountry
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
}

type Customer interface {
	// CustomerID @ui: column_name="ID"
	CustomerID() CustomerID
	FirstName() FirstName
	LastName() LastName
	Email() Email
	// AddressID @ui: column_name="Address", column_display="Address"
	AddressID() AddressID
	// StoreID @ui: column_name="Store", column_display="StoreID"
	StoreID() StoreID
	Activebool() Active
	Active() Active
	// CreateDate @ui: column_name="Created", column_format="timestamp_ms"
	CreateDate() CreateDate
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Address(target Address) Address
	Store(target Store) Store
	Rentals(target Rental, via Rental) []Rental
	Payments(target Payment, via Payment) []Payment
	Watchlists(target Watchlist, via Watchlist) []Watchlist
	Holds(target Hold, via Hold) []Hold
}

type Film interface {
	// FilmID @ui: column_name="ID"
	FilmID() FilmID
	Title() Title
	Description() Description
	ReleaseYear() ReleaseYear
	LanguageID() LanguageID
	// RentalDuration @ui: column_name="Rental Days"
	RentalDuration() RentalDuration
	// RentalRate @ui: column_format="currency"
	RentalRate() RentalRate
	Length() Length
	// ReplacementCost @ui: column_format="currency"
	ReplacementCost() ReplacementCost
	Rating() Rating
	SpecialFeatures() SpecialFeatures
	Fulltext() Fulltext
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Language(target Language) Language
	Actors(target Actor, via FilmActor) []Actor
	Categories(target Category, via FilmCategory) []Category
	Inventories(target Inventory, via Inventory) []Inventory
	Reviews(target FilmReview, via FilmReview) []FilmReview
}

type FilmActor interface {
	FilmID() FilmID
	ActorID() ActorID
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Actor(target Actor) Actor
	Film(target Film) Film
}

type FilmCategory interface {
	FilmID() FilmID
	CategoryID() CategoryID
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Category(target Category) Category
	Film(target Film) Film
}

type Inventory interface {
	// InventoryID @ui: column_name="ID"
	InventoryID() InventoryID
	// FilmID @ui: column_name="Film", column_display="{{.Title}}"
	FilmID() FilmID
	// StoreID @ui: column_name="Store"
	StoreID() StoreID
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	// Retired: a copy taken out of circulation; it is never in stock again.
	Retired() Retired
	Film(target Film) Film
	Store(target Store) Store
	Rentals(target Rental, via Rental) []Rental
}

type Language interface {
	// LanguageID @ui: column_name="ID"
	LanguageID() LanguageID
	Name() Name
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
}

type Payment interface {
	// PaymentID @ui: column_name="ID"
	PaymentID() PaymentID
	// CustomerID @ui: column_name="Customer", column_display="{{.LastName}}, {{.FirstName}}"
	CustomerID() CustomerID
	// Amount @ui: column_format="currency"
	Amount() Amount
	// PaymentDate @ui: column_format="timestamp_ms"
	PaymentDate() PaymentDate
	// RentalID @ui: column_name="Rental"
	RentalID() RentalID
	// StaffID @ui: column_name="Staff", column_display="{{.LastName}}, {{.FirstName}}"
	StaffID() StaffID
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Customer(target Customer) Customer
	Rental(target Rental) Rental
	Staff(target Staff) Staff
}

type Rental interface {
	// RentalID @ui: column_name="ID"
	RentalID() RentalID
	// CustomerID @ui: column_name="Customer", column_display="{{.LastName}}, {{.FirstName}}"
	CustomerID() CustomerID
	// InventoryID @ui: column_name="Copy"
	InventoryID() InventoryID
	// RentalDate @ui: column_format="timestamp_ms"
	RentalDate() RentalDate
	// ReturnDate @ui: column_format="timestamp_ms"
	ReturnDate() *ReturnDate
	// StaffID @ui: column_name="Staff", column_display="{{.LastName}}, {{.FirstName}}"
	StaffID() StaffID
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Customer(target Customer) Customer
	Inventory(target Inventory) Inventory
	Staff(target Staff) Staff
	Payments(target Payment, via Payment) []Payment
	FeeAdjustments(target FeeAdjustment, via FeeAdjustment) []FeeAdjustment
}

type Staff interface {
	// StaffID @ui: column_name="ID"
	StaffID() StaffID
	FirstName() FirstName
	LastName() LastName
	Email() Email
	Username() Username
	// Password @xyz: private
	Password() Password
	Active() Active
	AddressID() AddressID
	StoreID() StoreID
	// Picture @xyz: private
	Picture() *Picture
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Address(target Address) Address
	Store(target Store) Store
	Rentals(target Rental, via Rental) []Rental
	Payments(target Payment, via Payment) []Payment
}

type Store interface {
	// StoreID @ui: column_name="ID"
	StoreID() StoreID
	AddressID() AddressID
	ManagerStaffID() ManagerStaffID
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Address(target Address) Address
	ManagerStaff(target Staff) Staff
	Inventories(target Inventory, via Inventory) []Inventory
	Customers(target Customer, via Customer) []Customer
	Policies(target StorePolicy, via StorePolicy) []StorePolicy
}

// Watchlist is a customer's "my list": films saved for later. Removing a film clears Active.
type Watchlist interface {
	// WatchlistID @ui: column_name="ID"
	WatchlistID() WatchlistID
	// CustomerID @ui: column_name="Customer", column_display="{{.LastName}}, {{.FirstName}}"
	CustomerID() CustomerID
	// FilmID @ui: column_name="Film", column_display="{{.Title}}"
	FilmID() FilmID
	// AddedAt @ui: column_name="Added", column_format="timestamp_ms"
	AddedAt() AddedAt
	Active() Active
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Customer(target Customer) Customer
	Film(target Film) Film
}

// FilmReview is a customer's star rating (1-5) of a film they rented.
type FilmReview interface {
	// FilmReviewID @ui: column_name="ID"
	FilmReviewID() FilmReviewID
	// CustomerID @ui: column_name="Customer", column_display="{{.LastName}}, {{.FirstName}}"
	CustomerID() CustomerID
	// FilmID @ui: column_name="Film", column_display="{{.Title}}"
	FilmID() FilmID
	Stars() Stars
	Body() Body
	// CreatedAt @ui: column_name="Written", column_format="timestamp_ms"
	CreatedAt() CreatedAt
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Customer(target Customer) Customer
	Film(target Film) Film
}

// Hold reserves the next copy of a film at a store: waiting, ready, collected or cancelled.
type Hold interface {
	// HoldID @ui: column_name="ID"
	HoldID() HoldID
	// CustomerID @ui: column_name="Customer", column_display="{{.LastName}}, {{.FirstName}}"
	CustomerID() CustomerID
	// FilmID @ui: column_name="Film", column_display="{{.Title}}"
	FilmID() FilmID
	// StoreID @ui: column_name="Store"
	StoreID() StoreID
	Status() HoldStatus
	// PlacedAt @ui: column_name="Placed", column_format="timestamp_ms"
	PlacedAt() PlacedAt
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Customer(target Customer) Customer
	Film(target Film) Film
	Store(target Store) Store
}

// FeeAdjustment changes what a rental owes: a waiver is negative. Balances include it.
type FeeAdjustment interface {
	// FeeAdjustmentID @ui: column_name="ID"
	FeeAdjustmentID() FeeAdjustmentID
	// RentalID @ui: column_name="Rental"
	RentalID() RentalID
	// StaffID @ui: column_name="Staff", column_display="{{.LastName}}, {{.FirstName}}"
	StaffID() StaffID
	// Amount @ui: column_format="currency"
	Amount() Amount
	Reason() Reason
	// CreatedAt @ui: column_name="Created", column_format="timestamp_ms"
	CreatedAt() CreatedAt
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Rental(target Rental) Rental
	Staff(target Staff) Staff
}

// StorePolicy is a store's editable rental rules: the late fee per day, how many days past due a copy
// counts as lost (beyond its rental duration), the balance and open rentals a customer may carry.
type StorePolicy interface {
	// StorePolicyID @ui: column_name="ID"
	StorePolicyID() StorePolicyID
	// StoreID @ui: column_name="Store"
	StoreID() StoreID
	// LateFeePerDay @ui: column_name="Late fee / day", column_format="currency"
	LateFeePerDay() LateFeePerDay
	// LostAfterExtraDays @ui: column_name="Lost after (extra days)"
	LostAfterExtraDays() LostAfterExtraDays
	// MaxBalance @ui: column_name="Max balance", column_format="currency"
	MaxBalance() MaxBalance
	// MaxOpenRentals @ui: column_name="Max open rentals"
	MaxOpenRentals() MaxOpenRentals
	// LastUpdate @ui: column_format="timestamp_ms"
	LastUpdate() LastUpdate
	Store(target Store) Store
}
