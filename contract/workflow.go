package contract

// The workflow layer: the page graph of dvdrental, declared the same way Spec declares the data graph.
//
// dvdrental grows from the "defaults are enough" proof into a DVD rental company (docs/PROMPT.md). The
// generated admin tables stay: every type keeps its own list page, reached from the sidebar. On top of
// them, the Workflow root declares the shared facts and the business rules of the original Sakila database
// (its functions and views, Section 5) as values, and the pages under /dvd/... read them.
//
// What this graph mirrors:
//
//   - HomePage (/dvd) is the launcher; "/" (ui/shared/gohtml.home.xyz) opens it. GetStarted is the generated
//     home's "Get Started" (the first type the sidebar lists).
//   - The moves with placement="sidebar" are the sidebar, in this order: the types of Spec with a
//     sidebar_icon, without the FilmActor and FilmCategory link tables.
//   - The breadcrumb's type crumb and its "+" are the current type's List and Create moves ({{ .Moves }});
//     its home / data / meta links leave the domain and are not pages of this graph.
//   - AdminPage (/dvd/admin) is the record-maintenance entry: the facts the rules compute, and the lists.
//
// Annotations are documented in grace/dine/contract/workflow.go; no template writes a URL.
//
// The store clock is now(): tools/rebase_dates.py moved the history to end on 2026-12-08. A rental is
// open while its ReturnDate is empty; revenue counts on the day of the rental it pays for.

// Q is a search query ("alien"); empty matches nothing.
type Q string

// PageNum is a 1-based page number of a paged list (?page_num=); 0 or missing is the first page.
type PageNum int32

// From and To bound the analytics to rental dates (2006-01-02, inclusive); empty is the whole history.
type From string
type To string

// Segment is an RFM segment (Champions, Loyal, New, At risk, Hibernating); empty is every customer.
type Segment string

// Workflow is the root of the page graph, as Spec is the root of the data graph.
//
// Shared facts (Section 6.1): the tables, and RentalFacts, one record per rental with its copy, film and
// category, from which the rules below are computed.
//
// Workflow @xyz: value="StoreNow = now()"
// Workflow @xyz: value="Blank = trim(' ')"
// Workflow @xyz: value="Films = table(Film)"
// Workflow @xyz: value="Copies = table(Inventory)"
// Workflow @xyz: value="Rentals = table(Rental)"
// Workflow @xyz: value="Payments = table(Payment)"
// Workflow @xyz: value="Customers = table(Customer)"
// Workflow @xyz: value="Categories = table(Category)"
// Workflow @xyz: value="FilmCat = map(join(table(FilmCategory), Categories, .CategoryID, .CategoryID), ({FilmID: .L.FilmID, CategoryID: .L.CategoryID, Category: .R.Name}))"
// Workflow @xyz: value="CopyFacts = map(join(join(Copies, Films, .FilmID, .FilmID), FilmCat, .R.FilmID, .FilmID), ({InventoryID: .L.L.InventoryID, StoreID: .L.L.StoreID, FilmID: .L.R.FilmID, CategoryID: .R.CategoryID, Retired: .L.L.Retired, Rate: .L.R.RentalRate, Duration: .L.R.RentalDuration, Replacement: .L.R.ReplacementCost}))"
// Workflow @xyz: value="RentalFacts = map(join(Rentals, CopyFacts, .InventoryID, .InventoryID), ({RentalID: .L.RentalID, CustomerID: .L.CustomerID, StaffID: .L.StaffID, InventoryID: .R.InventoryID, StoreID: .R.StoreID, FilmID: .R.FilmID, CategoryID: .R.CategoryID, Rate: .R.Rate, Duration: .R.Duration, Replacement: .R.Replacement, RentalDate: .L.RentalDate, DueDate: add_days(.L.RentalDate, .R.Duration), Open: .L.ReturnDate == nil, ReturnDays: days_between(.L.RentalDate, .L.ReturnDate ?? StoreNow)}))"
// Workflow @xyz: value="PaidByRental = group(Payments, .RentalID, .Amount)"
// Workflow @xyz: value="RevenueFacts = map(join(Payments, RentalFacts, .RentalID, .RentalID), ({PaymentID: .L.PaymentID, Amount: .L.Amount, StaffID: .L.StaffID, CustomerID: .L.CustomerID, StoreID: .R.StoreID, FilmID: .R.FilmID, CategoryID: .R.CategoryID, RentalDate: .R.RentalDate}))"
//
// Store policy (StorePolicy): the editable rules, by store.
//
// Workflow @xyz: value="LateFee(s int) = sum(map(filter(table(StorePolicy), .StoreID == s), .LateFeePerDay))"
// Workflow @xyz: value="LostAfter(s int) = sum(map(filter(table(StorePolicy), .StoreID == s), .LostAfterExtraDays))"
// Workflow @xyz: value="MaxBalance(s int) = sum(map(filter(table(StorePolicy), .StoreID == s), .MaxBalance))"
// Workflow @xyz: value="MaxOpen(s int) = sum(map(filter(table(StorePolicy), .StoreID == s), .MaxOpenRentals))"
//
// Open, overdue and lost rentals (rule 2). Lost: kept more than its rental duration past the due date
// (plus the store's extra days), charged at replacement cost.
//
// Workflow @xyz: value="OpenRentals = filter(RentalFacts, .Open)"
// Workflow @xyz: value="Overdue = filter(OpenRentals, StoreNow > .DueDate)"
// Workflow @xyz: value="LostRentals = filter(OpenRentals, days_between(.DueDate, StoreNow) > .Duration + LostAfter(.StoreID))"
//
// inventory_in_stock, inventory_held_by_customer, film_in_stock, film_not_in_stock (rule 3). A retired
// copy is never in stock.
//
// Workflow @xyz: value="OpenCopyIDs = map(OpenRentals, .InventoryID)"
// Workflow @xyz: value="StockFacts = filter(CopyFacts, !.Retired and !(.InventoryID in OpenCopyIDs))"
// Workflow @xyz: value="StockIDs = map(StockFacts, .InventoryID)"
// Workflow @xyz: value="InStock(i int) = i in StockIDs"
// Workflow @xyz: value="HeldBy(i int) = sum(map(filter(OpenRentals, .InventoryID == i), .CustomerID))"
// Workflow @xyz: value="FilmInStock(f int, s int) = map(filter(StockFacts, .FilmID == f and .StoreID == s), .InventoryID)"
// Workflow @xyz: value="FilmNotInStock(f int, s int) = map(filter(CopyFacts, .FilmID == f and .StoreID == s and !(.InventoryID in StockIDs)), .InventoryID)"
//
// get_customer_balance (rule 4): rental fees, plus the late fee per day overdue, plus the replacement cost
// of a lost copy, plus fee adjustments (waivers are negative), minus payments.
//
// Workflow @xyz: value="Charges = map(RentalFacts, ({RentalID: .RentalID, CustomerID: .CustomerID, Rent: .Rate, Late: float(max(0, .ReturnDays - .Duration)) * LateFee(.StoreID), Lost: .Open and .ReturnDays - .Duration > .Duration + LostAfter(.StoreID) ? .Replacement : 0.0}))"
// Workflow @xyz: value="ChargedBy = group(Charges, .CustomerID, .Rent + .Late + .Lost)"
// Workflow @xyz: value="PaidBy = group(Payments, .CustomerID, .Amount)"
// Workflow @xyz: value="AdjustedBy = group(join(table(FeeAdjustment), RentalFacts, .RentalID, .RentalID), .R.CustomerID, .L.Amount)"
// Workflow @xyz: value="Charged(c int) = sum(map(filter(ChargedBy, .Key == c), .Sum))"
// Workflow @xyz: value="Paid(c int) = sum(map(filter(PaidBy, .Key == c), .Sum))"
// Workflow @xyz: value="Adjusted(c int) = sum(map(filter(AdjustedBy, .Key == c), .Sum))"
// Workflow @xyz: value="Balance(c int) = round((Charged(c) + Adjusted(c) - Paid(c)) * 100) / 100"
//
// last_day and rewards_report (rule 5): customers with at least minPurchases payments and minAmount spent
// in the last complete month with activity (the history has gaps, as the original's did).
//
// Workflow @xyz: value="MonthStart(y int, m int) = date(format('%d-%s%d-01', y, m < 10 ? '0' : Blank, m))"
// Workflow @xyz: value="LastDay(t time) = add_days(MonthStart(month(t) == 12 ? year(t) + 1 : year(t), month(t) == 12 ? 1 : month(t) + 1), -1)"
// Workflow @xyz: value="YM(t time) = year(t) * 100 + month(t)"
// Workflow @xyz: value="RewardsMonth = max(map(filter(Payments, YM(.PaymentDate) < YM(StoreNow)), YM(.PaymentDate)))"
// Workflow @xyz: value="RewardsReport(minPurchases int, minAmount float) = filter(group(filter(Payments, YM(.PaymentDate) == RewardsMonth), .CustomerID, .Amount), .Obs >= minPurchases and .Sum >= minAmount)"
//
// The views (rule 6): film_list, actor_info, customer_list, staff_list, sales_by_store and
// sales_by_film_category.
//
// Workflow @xyz: value="MaxFilmID = max(map(Films, .FilmID))"
// Workflow @xyz: value="FilmActors = join(table(FilmActor), table(Actor), .ActorID, .ActorID)"
// Workflow @xyz: value="CastByFilm = partition(sort_by(FilmActors, .L.FilmID), .L.FilmID, MaxFilmID + 1)"
// Workflow @xyz: value="NoNames = filter([Blank], false)"
// Workflow @xyz: value="FilmCast(f int) = f > 0 and f <= MaxFilmID ? map(CastByFilm[f], .R.FirstName + ' ' + .R.LastName) : NoNames"
// Workflow @xyz: value="FilmList = map(join(Films, FilmCat, .FilmID, .FilmID), ({FilmID: .L.FilmID, Title: .L.Title, Category: .R.Category, Price: .L.RentalRate, Length: .L.Length, Rating: .L.Rating, Actors: join_text(FilmCast(.L.FilmID), ', ')}))"
// Workflow @xyz: value="ActorInfo(a int) = sort_by(map(join(filter(table(FilmActor), .ActorID == a), FilmList, .FilmID, .FilmID), ({Category: .R.Category, Title: .R.Title, FilmID: .R.FilmID})), .Category)"
// Workflow @xyz: value="CustomerList = map(join(join(join(Customers, table(Address), .AddressID, .AddressID), table(City), .R.CityID, .CityID), table(Country), .R.CountryID, .CountryID), ({CustomerID: .L.L.L.CustomerID, Name: .L.L.L.FirstName + ' ' + .L.L.L.LastName, Address: .L.L.R.Address, City: .L.R.City, Country: .R.Country, Phone: .L.L.R.Phone, Active: .L.L.L.Active, StoreID: .L.L.L.StoreID}))"
// Workflow @xyz: value="StaffList = map(table(Staff), ({StaffID: .StaffID, Name: .FirstName + ' ' + .LastName, StoreID: .StoreID, Email: .Email}))"
// Workflow @xyz: value="StaffName(s int) = join_text(map(filter(StaffList, .StaffID == s), .Name), Blank)"
// Workflow @xyz: value="SalesByStore = map(join(group(RevenueFacts, .StoreID, .Amount), table(Store), .Key, .StoreID), ({StoreID: .L.Key, Manager: StaffName(.R.ManagerStaffID), Total: .L.Sum}))"
// Workflow @xyz: value="CategoryName(c int) = join_text(map(filter(Categories, .CategoryID == c), .Name), Blank)"
// Workflow @xyz: value="SalesByFilmCategory = sort_by(map(group(RevenueFacts, .CategoryID, .Amount), ({CategoryID: .Key, Category: CategoryName(.Key), Total: .Sum})), .Total, true)"
//
// Leaderboards (the Section 2 oracles).
//
// Workflow @xyz: value="SalesByStaff = map(group(RevenueFacts, .StaffID, .Amount), ({StaffID: .Key, Name: StaffName(.Key), Total: .Sum}))"
// Workflow @xyz: value="ActorName(a int) = join_text(map(filter(table(Actor), .ActorID == a), .FirstName + ' ' + .LastName), Blank)"
// Workflow @xyz: value="TopActors = map(take(sort_by(group(table(FilmActor), .ActorID, 1.0), .Obs, true), 5), ({ActorID: .Key, Name: ActorName(.Key), Films: .Obs}))"
// Workflow @xyz: value="CustomerName(c int) = join_text(map(filter(Customers, .CustomerID == c), .FirstName + ' ' + .LastName), Blank)"
// Workflow @xyz: value="TopCustomers = map(take(sort_by(PaidBy, .Sum, true), 5), ({CustomerID: .Key, Name: CustomerName(.Key), Total: .Sum}))"
// Workflow @xyz: value="FilmTitle(f int) = join_text(map(filter(Films, .FilmID == f), .Title), Blank)"
// Workflow @xyz: value="MostRented = map(take(sort_by(group(RentalFacts, .FilmID, 1.0), .Obs, true), 5), ({FilmID: .Key, Title: FilmTitle(.Key), Rentals: .Obs}))"
// Workflow @xyz: value="Money(v float) = format('$%.2f', v)"
//
// The customer app (Section 6.2). A card is one poster: its gradient comes from the film and its category,
// InStock from film_in_stock at the customer's store.
//
// Workflow @xyz: value="FilmIDs = map(Films, .FilmID)"
// Workflow @xyz: value="CustomerIDs = map(Customers, .CustomerID)"
// Workflow @xyz: value="ActorIDs = map(table(Actor), .ActorID)"
// Workflow @xyz: value="FilmCatID(f int) = sum(map(filter(FilmCat, .FilmID == f), .CategoryID))"
// Workflow @xyz: value="FilmRow(f int) = first(filter(FilmList, .FilmID == f))"
// Workflow @xyz: value="CustStore(c int) = sum(map(filter(Customers, .CustomerID == c), .StoreID))"
// Workflow @xyz: value="Card(f int, c int, s int, badge string) = let r = FilmRow(f); ({FilmID: f, CustomerID: c, Title: r.Title, Rating: r.Rating, Length: r.Length, Category: r.Category, Hue: (f * 47) % 360, Hue2: (FilmCatID(f) * 53) % 360, InStock: len(FilmInStock(f, s)) > 0, Badge: badge})"
// Workflow @xyz: value="RentCount = group(RentalFacts, .FilmID, 1.0)"
// Workflow @xyz: value="RentCountOf(f int) = sum(map(filter(RentCount, .Key == f), .Obs))"
// Workflow @xyz: value="Popular = map(sort_by(RentCount, .Obs, true), .Key)"
// Workflow @xyz: value="MyRentals(c int) = sort_by(filter(RentalFacts, .CustomerID == c), .RentalDate, true)"
// Workflow @xyz: value="MyFilms(c int) = distinct(map(MyRentals(c), .FilmID))"
//
// The shelves: continue (or rent again), because you rented, your genres, top 10 at your store over the
// last 7 days of activity, new to the shelf, hidden gems, starring your favourite actor, then a shelf per
// category.
//
// Workflow @xyz: value="ContinueIDs(c int) = any(MyRentals(c), .Open) ? map(filter(MyRentals(c), .Open), .FilmID) : take(MyFilms(c), 20)"
// Workflow @xyz: value="ContinueTitle(c int) = any(MyRentals(c), .Open) ? 'Continue: due back soon' : 'Rent again'"
// Workflow @xyz: value="LastFilm(c int) = len(MyRentals(c)) > 0 ? first(MyRentals(c)).FilmID : 0"
// Workflow @xyz: value="AlsoRented(f int) = let cs = distinct(map(filter(RentalFacts, .FilmID == f), .CustomerID)); map(take(sort_by(group(filter(RentalFacts, .FilmID != f and .CustomerID in cs), .FilmID, 1.0), .Obs, true), 40), .Key)"
// Workflow @xyz: value="BecauseYouRented(c int) = take(filter(AlsoRented(LastFilm(c)), !(# in MyFilms(c))), 20)"
// Workflow @xyz: value="TopCats(c int) = map(take(sort_by(group(MyRentals(c), .CategoryID, 1.0), .Obs, true), 2), .Key)"
// Workflow @xyz: value="GenreIDs(c int) = take(filter(Popular, FilmCatID(#) in TopCats(c) and !(# in MyFilms(c))), 20)"
// Workflow @xyz: value="GenreTitle(c int) = 'Your genres: ' + join_text(map(TopCats(c), CategoryName(#)), ' & ')"
// Workflow @xyz: value="LatestRental = max(map(Rentals, .RentalDate))"
// Workflow @xyz: value="Top10(s int) = map(take(sort_by(group(filter(RentalFacts, .StoreID == s and .RentalDate > add_days(LatestRental, -7)), .FilmID, 1.0), .Obs, true), 10), .Key)"
// Workflow @xyz: value="NewIDs = take(distinct(map(sort_by(filter(Copies, !.Retired), .InventoryID, true), .FilmID)), 20)"
// Workflow @xyz: value="ReviewStats = group(table(FilmReview), .FilmID, float(.Stars))"
// Workflow @xyz: value="GemIDs = map(take(sort_by(filter(join(ReviewStats, RentCount, .Key, .Key), .L.Obs >= 2 and .L.Sum / float(.L.Obs) >= 4.0 and .R.Obs <= 20), .L.Sum / float(.L.Obs), true), 20), .L.Key)"
// Workflow @xyz: value="FavActor(c int) = let g = sort_by(group(filter(table(FilmActor), .FilmID in MyFilms(c)), .ActorID, 1.0), .Obs, true); len(g) > 0 ? first(g).Key : 0"
// Workflow @xyz: value="StarringIDs(c int) = take(filter(map(filter(table(FilmActor), .ActorID == FavActor(c)), .FilmID), !(# in MyFilms(c))), 20)"
// Workflow @xyz: value="CatIDs(k int) = take(filter(Popular, FilmCatID(#) == k), 20)"
// Workflow @xyz: value="FixedShelves(c int) = let s = CustStore(c); [{Key: 'continue', Title: ContinueTitle(c), Cards: map(ContinueIDs(c), Card(#, c, s, Blank))}, {Key: 'because', Title: 'Because you rented ' + FilmTitle(LastFilm(c)), Cards: map(BecauseYouRented(c), Card(#, c, s, Blank))}, {Key: 'genres', Title: GenreTitle(c), Cards: map(GenreIDs(c), Card(#, c, s, Blank))}, {Key: 'top10', Title: format('Top 10 at store %d', s), Cards: map(Top10(s), Card(#, c, s, format('%d', #index + 1)))}, {Key: 'new', Title: 'New to the shelf', Cards: map(NewIDs, Card(#, c, s, 'New'))}, {Key: 'gems', Title: 'Hidden gems', Cards: map(GemIDs, Card(#, c, s, Blank))}, {Key: 'starring', Title: 'Starring ' + ActorName(FavActor(c)), Cards: map(StarringIDs(c), Card(#, c, s, Blank))}]"
// Workflow @xyz: value="CategoryShelves(c int) = let s = CustStore(c); map(sort_by(Categories, .Name), (let k = .CategoryID; ({Key: format('cat-%d', k), Title: .Name, Cards: map(CatIDs(k), Card(#, c, s, Blank))})))"
// Workflow @xyz: value="HeroID(c int) = len(Top10(CustStore(c))) > 0 ? first(Top10(CustStore(c))) : first(Popular)"
//
// Demo profiles (no sign-in): top renters, customers renting now, those with the largest balance and the
// most lapsed, then recent renters until there are 12.
//
// Workflow @xyz: value="ActiveIDs = map(filter(Customers, .Active), .CustomerID)"
// Workflow @xyz: value="ByLastRental = distinct(map(sort_by(RentalFacts, .RentalDate, true), .CustomerID))"
// Workflow @xyz: value="DemoTop = map(take(TopCustomers, 3), .CustomerID)"
// Workflow @xyz: value="DemoRecent = take(distinct(map(sort_by(OpenRentals, .RentalDate, true), .CustomerID)), 3)"
// Workflow @xyz: value="BalanceRows = map(ActiveIDs, ({CustomerID: #, Balance: Balance(#)}))"
// Workflow @xyz: value="DemoOwing = map(take(sort_by(BalanceRows, .Balance, true), 3), .CustomerID)"
// Workflow @xyz: value="DemoLapsed = let xs = filter(ByLastRental, # in ActiveIDs); drop(xs, len(xs) - 3)"
// Workflow @xyz: value="DemoIDs = take(distinct(concat(DemoTop, DemoRecent, DemoOwing, DemoLapsed, take(ByLastRental, 24))), 12)"
// Workflow @xyz: value="Tag(c int) = c in DemoTop ? 'Top renter' : c in DemoRecent ? 'Renting now' : c in DemoOwing ? 'Has a balance' : c in DemoLapsed ? 'Lapsed' : 'Regular'"
// Workflow @xyz: value="CustRow(c int) = first(filter(Customers, .CustomerID == c))"
// Workflow @xyz: value="Profile(c int) = let r = CustRow(c); ({CustomerID: c, Name: r.FirstName + ' ' + r.LastName, Initials: first(split(r.FirstName, Blank)) + first(split(r.LastName, Blank)), Hue: (c * 37) % 360, Tag: Tag(c), Balance: Balance(c), StoreID: r.StoreID})"
//
// Film detail, availability and similar films.
//
// Workflow @xyz: value="NextDue(f int, s int) = let due = map(filter(OpenRentals, .FilmID == f and .StoreID == s), .DueDate); len(due) > 0 ? format_date(min(due)) : Blank"
// Workflow @xyz: value="CastIDs(f int) = map(filter(table(FilmActor), .FilmID == f), .ActorID)"
// Workflow @xyz: value="Overlap(f int, g int) = count(CastIDs(g), # in CastIDs(f))"
// Workflow @xyz: value="MoreLikeIDs(f int) = map(take(sort_by(map(filter(FilmCat, .CategoryID == FilmCatID(f) and .FilmID != f), ({F: .FilmID, Score: Overlap(f, .FilmID) * 1000 + RentCountOf(.FilmID)})), .Score, true), 12), .F)"
// Workflow @xyz: value="ActorFilmIDs(a int) = map(filter(table(FilmActor), .ActorID == a), .FilmID)"
//
// Search: lower-case text of title, category, rating, cast and description; an empty query matches nothing.
//
// Workflow @xyz: value="SearchText = map(join(FilmList, Films, .FilmID, .FilmID), ({FilmID: .L.FilmID, Title: .L.Title, Category: .L.Category, Rating: .L.Rating, Length: .L.Length, Text: lower(.L.Title + ' ' + .L.Category + ' ' + .L.Rating + ' ' + .L.Actors + ' ' + .R.Description)}))"
// Workflow @xyz: value="Hits(q string) = filter(SearchText, trim(q) != Blank and contains(.Text, lower(trim(q))))"
// Workflow @xyz: value="Band(n int) = n < 90 ? 'under 90 min' : n <= 120 ? '90-120 min' : 'over 120 min'"
// Workflow @xyz: value="PageCount(n int, size int) = max(1, len(range(0, n, size)))"
// Workflow @xyz: value="PaidFor(r int) = sum(map(filter(PaidByRental, .Key == r), .Sum))"
//
// The counter and the store (Sections 6.3 and 6.4). Today is the store clock's calendar day. A rental's
// charges are its rent, the late fee per day kept past its duration and, while it is lost, the replacement
// cost (get_customer_balance per rental); Owed adds its fee adjustments and subtracts its payments.
//
// Workflow @xyz: value="StoreIDs = map(table(Store), .StoreID)"
// Workflow @xyz: value="Today = date(format_date(StoreNow))"
// Workflow @xyz: value="AdjFor(r int) = sum(map(filter(table(FeeAdjustment), .RentalID == r), .Amount))"
// Workflow @xyz: value="LateOf(r int) = sum(map(filter(Charges, .RentalID == r), .Late))"
// Workflow @xyz: value="LostOf(r int) = sum(map(filter(Charges, .RentalID == r), .Lost))"
// Workflow @xyz: value="CustomerSearch = map(join(CustomerList, Customers, .CustomerID, .CustomerID), ({CustomerID: .L.CustomerID, Name: .L.Name, Phone: .L.Phone, Email: .R.Email, StoreID: .L.StoreID, Active: .L.Active, Text: lower(.L.Name + ' ' + .R.Email + ' ' + .L.Phone)}))"
// Workflow @xyz: value="CustHits(q string) = filter(CustomerSearch, trim(q) != Blank and contains(.Text, lower(trim(q))))"
// Workflow @xyz: value="CounterRow(c int, s int, q string) = let r = first(filter(CustomerSearch, .CustomerID == c)); ({CustomerID: c, StoreID: s, Q: q, InventoryID: 0, RentalID: 0, Name: r.Name, Email: r.Email, Phone: r.Phone, Home: r.StoreID, Active: r.Active, Owes: Money(Balance(c)), Open: count(OpenRentals, .CustomerID == c), Late: count(Overdue, .CustomerID == c)})"
// Workflow @xyz: value="Pct(n int, d int) = d > 0 ? format('%.1f%%', float(n) * 100.0 / float(d)) : '-'"
//
// Merchandising (Section 6.5). Utilisation is rentals per copy in circulation: a retired copy leaves it and
// the shelf. Depth vs demand compares a film's copies at a store with its average concurrent rentals there
// (rental days over the days of history).
//
// Workflow @xyz: value="ActiveCopies = filter(CopyFacts, !.Retired)"
// Workflow @xyz: value="CopiesPerFilm = group(ActiveCopies, .FilmID, 1.0)"
// Workflow @xyz: value="Utilisation = sort_by(map(join(join(RentCount, CopiesPerFilm, .Key, .Key), Films, .L.Key, .FilmID), ({FilmID: .R.FilmID, Title: .R.Title, Rentals: .L.L.Obs, Copies: .L.R.Obs, PerCopy: float(.L.L.Obs) / float(.L.R.Obs)})), .PerCopy, true)"
// Workflow @xyz: value="StockedIDs = distinct(map(Copies, .FilmID))"
// Workflow @xyz: value="NeverStocked = sort_by(filter(Films, !(.FilmID in StockedIDs)), .Title)"
// Workflow @xyz: value="RentedIDs = map(RentCount, .Key)"
// Workflow @xyz: value="NeverRented = filter(StockedIDs, !(# in RentedIDs))"
// Workflow @xyz: value="RevenueByFilm = sort_by(group(RevenueFacts, .FilmID, .Amount), .Sum, true)"
// Workflow @xyz: value="FilmRevenue = sum(map(RevenueByFilm, .Sum))"
// Workflow @xyz: value="ParetoCum = cumsum(map(RevenueByFilm, .Sum))"
// Workflow @xyz: value="ParetoPoints = map(range(len(ParetoCum)), point(format('%04d', # + 1), round(ParetoCum[#] / FilmRevenue * 1000.0) / 10.0))"
// Workflow @xyz: value="TopFifth = len(range(0, len(RevenueByFilm), 5))"
// Workflow @xyz: value="Top20Share = sum(map(take(RevenueByFilm, TopFifth), .Sum)) / FilmRevenue * 100.0"
// Workflow @xyz: value="FirstRental = min(map(Rentals, .RentalDate))"
// Workflow @xyz: value="Span = max(1, days_between(FirstRental, LatestRental))"
// Workflow @xyz: value="RentalsByFilm = partition(sort_by(RentalFacts, .FilmID), .FilmID, MaxFilmID + 1)"
// Workflow @xyz: value="ShelfByFilm = partition(sort_by(ActiveCopies, .FilmID), .FilmID, MaxFilmID + 1)"
// Workflow @xyz: value="Depth = flatten(map(StockedIDs, (let f = #; map(StoreIDs, (let s = #; let cs = count(ShelfByFilm[f], .StoreID == s); let d = float(sum(map(filter(RentalsByFilm[f], .StoreID == s), .ReturnDays))) / float(Span); ({FilmID: f, StoreID: s, Copies: cs, Concurrent: round(d * 100.0) / 100.0, Ratio: cs > 0 ? round(d / float(cs) * 100.0) / 100.0 : 0.0}))))))"
// Workflow @xyz: value="RevFilm = join(RevenueFacts, Films, .FilmID, .FilmID)"
// Workflow @xyz: value="RentFilm = join(RentalFacts, Films, .FilmID, .FilmID)"
// Workflow @xyz: value="FeatureNames = ['Trailers', 'Commentaries', 'Deleted Scenes', 'Behind the Scenes']"
// Workflow @xyz: value="LanguageName(l int) = join_text(map(filter(table(Language), .LanguageID == l), trim(.Name)), Blank)"
//
// Analytics and marketing (Sections 6.6 and 6.7). Months are year*100+month keys. The history has gaps, so
// a cohort's "next month" is the next month with rentals. Receivables, cohorts, RFM and churn cover the
// whole history; the insights page filters the rest by its range and store.
//
// Workflow @xyz: value="MonthLabel(m int) = format('%d-%02d', int(m / 100), m % 100)"
// Workflow @xyz: value="DayNames = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']"
// Workflow @xyz: value="MaxRentalID = max(map(Rentals, .RentalID))"
// Workflow @xyz: value="PaidDense = partition(sort_by(PaidByRental, .Key), .Key, MaxRentalID + 1)"
// Workflow @xyz: value="Unpaid = filter(RentalFacts, len(PaidDense[.RentalID]) == 0)"
// Workflow @xyz: value="AgeBuckets = [{Label: '0-30 days', Lo: 0, Hi: 30}, {Label: '31-90 days', Lo: 31, Hi: 90}, {Label: 'over 90 days', Lo: 91, Hi: 1000000}]"
// Workflow @xyz: value="Ageing = map(AgeBuckets, (let lo = .Lo; let hi = .Hi; let xs = filter(Unpaid, days_between(.RentalDate, StoreNow) >= lo and days_between(.RentalDate, StoreNow) <= hi); ({Label: .Label, N: len(xs), Amount: sum(map(xs, .Rate))})))"
// Workflow @xyz: value="MaxCustID = max(CustomerIDs)"
// Workflow @xyz: value="RentalsByCust = partition(sort_by(RentalFacts, .CustomerID), .CustomerID, MaxCustID + 1)"
// Workflow @xyz: value="AllMonths = map(group(RentalFacts, YM(.RentalDate), 1.0), .Key)"
// Workflow @xyz: value="Renters = filter(CustomerIDs, len(RentalsByCust[#]) > 0)"
// Workflow @xyz: value="CustYM = map(Renters, (let c = #; let ms = distinct(map(RentalsByCust[c], YM(.RentalDate))); ({CustomerID: c, First: min(ms), Months: ms})))"
// Workflow @xyz: value="CohortRow(i int) = let m = AllMonths[i]; let cs = filter(CustYM, .First == m); let n = float(max(1, len(cs))); ({Month: MonthLabel(m), Size: len(cs), Values: map(range(len(AllMonths)), (let k = #; i + k < len(AllMonths) ? float(count(cs, AllMonths[i + k] in .Months)) * 100.0 / n : nan()))})"
// Workflow @xyz: value="Cohorts = filter(map(range(len(AllMonths)), CohortRow(#)), .Size > 0)"
// Workflow @xyz: value="CohortMap = heatmap_bands('Cohorts: the share of each first-rental month renting again', 'percent of the cohort with a rental in each later month with rentals (the history has gaps); month 0 is 100% by definition', 'last', '% renting', 'cohorts', map(Cohorts, band_row(format('%d customers', .Size), .Month, .Values)), map(range(len(AllMonths)), format('month %d', #)))"
// Workflow @xyz: value="RFMBase = map(Renters, (let c = #; let rs = RentalsByCust[c]; ({CustomerID: c, Recency: float(days_between(max(map(rs, .RentalDate)), StoreNow)), Frequency: float(len(rs)), Monetary: Paid(c)})))"
// Workflow @xyz: value="RRank = rank_avg(map(RFMBase, -.Recency))"
// Workflow @xyz: value="FRank = rank_avg(map(RFMBase, .Frequency))"
// Workflow @xyz: value="MRank = rank_avg(map(RFMBase, .Monetary))"
// Workflow @xyz: value="RFMN = float(max(1, len(RFMBase)))"
// Workflow @xyz: value="SegmentOf(r float, f float) = r >= 4.0 ? (f >= 4.0 ? 'Champions' : 'New') : (f >= 4.0 ? 'Loyal' : (r >= 3.0 or f >= 3.0 ? 'At risk' : 'Hibernating'))"
// Workflow @xyz: value="RFM = map(RFMBase, (let i = #index; let r = ceil(RRank[i] * 5.0 / RFMN); let f = ceil(FRank[i] * 5.0 / RFMN); ({CustomerID: .CustomerID, R: r, F: f, M: ceil(MRank[i] * 5.0 / RFMN), Recency: .Recency, Frequency: .Frequency, Monetary: .Monetary, Segment: SegmentOf(r, f)})))"
// Workflow @xyz: value="SegmentNames = ['Champions', 'Loyal', 'New', 'At risk', 'Hibernating']"
// Workflow @xyz: value="RFMByCust = partition(sort_by(RFM, .CustomerID), .CustomerID, MaxCustID + 1)"
// Workflow @xyz: value="SegOf(c int) = c >= 0 and c <= MaxCustID and len(RFMByCust[c]) > 0 ? first(RFMByCust[c]).Segment : 'No rentals'"
// Workflow @xyz: value="MonthsSpan = (year(LatestRental) - year(FirstRental)) * 12 + month(LatestRental) - month(FirstRental) + 1"
// Workflow @xyz: value="CalYM(k int) = let z = month(FirstRental) - 1 + k; (year(FirstRental) + int(z / 12)) * 100 + z % 12 + 1"
// Workflow @xyz: value="Churn = filter(map(range(1, MonthsSpan, 1), (let k = #; let p = CalYM(k - 1); let m = CalYM(k); let prev = filter(CustYM, p in .Months); ({Month: m, Base: len(prev), Rate: len(prev) > 0 ? float(count(prev, !(m in .Months))) * 100.0 / float(len(prev)) : 0.0}))), .Base > 0)"
// Workflow @xyz: value="RevByFilmP = partition(sort_by(RevenueFacts, .FilmID), .FilmID, MaxFilmID + 1)"
// Workflow @xyz: value="FeatureCount(s string) = len(filter(split(trim(s, '{}'), ','), # != Blank))"
// Workflow @xyz: value="FilmAttr = map(filter(Films, .FilmID in StockedIDs), (let f = .FilmID; [float(.RentalRate), float(.Length), float(.ReplacementCost), float(.RentalDuration), float(len(CastByFilm[f])), float(FeatureCount(.SpecialFeatures)), float(len(RentalsByFilm[f])), sum(map(RevByFilmP[f], .Amount))]))"
// Workflow @xyz: value="AttrNames = ['rental rate', 'length', 'replacement', 'duration', 'actors', 'features', 'rentals', 'revenue']"
// Workflow @xyz: value="CorrMap = corr_matrix('Film attributes against demand', 'Spearman rank correlation over the stocked films', 'films', FilmAttr, AttrNames)"
// Workflow @xyz: value="RateRentals = pearson(map(FilmAttr, #[0]), map(FilmAttr, #[6]))"
// Workflow @xyz: value="AlsoCounts(f int) = let cs = distinct(map(RentalsByFilm[f], .CustomerID)); take(sort_by(group(filter(RentalFacts, .FilmID != f and .CustomerID in cs), .FilmID, 1.0), .Obs, true), 10)"
// Workflow @xyz: value="CountryOf(c int) = join_text(map(filter(CustomerList, .CustomerID == c), .Country), Blank)"
// Workflow @xyz: value="CityName(c int) = join_text(map(filter(table(City), .CityID == c), .City), Blank)"
type Workflow interface {
	Home() HomePage
}

// HomePage is the launcher (Section 6.9): two doors, "I'm a customer" and "I work here", and the staff role grid.
//
// HomePage @ui: route="/dvd", title="Sakila+"
// HomePage @xyz: value="Q = Blank"
// HomePage @xyz: value="Segment = Blank"
// HomePage @xyz: value="From = Blank"
// HomePage @xyz: value="To = Blank"
// HomePage @xyz: value="Facts = [{Key: 'films', Label: 'films', Value: format('%d', len(Films))}, {Key: 'shelf', Label: 'copies on the shelf', Value: format('%d', len(StockIDs))}, {Key: 'out', Label: 'out now', Value: format('%d', len(OpenRentals))}, {Key: 'customers', Label: 'customers', Value: format('%d', len(Customers))}]"
type HomePage interface {
	// GetStarted @ui: label="Get Started"
	GetStarted() ActorsPage
	// Customer @ui: label="I'm a customer", icon="collection-play"
	Customer(Q) WhoPage
	// Counter @ui: label="Counter", icon="upc-scan", args="1,,1"
	Counter(StoreID, Q, PageNum) CounterPage
	// Store @ui: label="Store", icon="shop", args="1,0"
	Store(StoreID, HoldID) StorePage
	// Catalog @ui: label="Catalogue", icon="collection", args="0,1,0"
	Catalog(FilmID, StoreID, InventoryID) CatalogPage
	// Insights @ui: label="Insights", icon="graph-up", args=",,0"
	Insights(From, To, StoreID) InsightsPage
	// Customers @ui: label="Customers", icon="people", args=",,1"
	Customers(Segment, Q, PageNum) MarketingPage
	// Exec @ui: label="Exec", icon="speedometer2"
	Exec() ExecPage

	// SideActor @ui: label="Actor", icon="person", placement="sidebar"
	SideActor() ActorsPage
	// SideAddress @ui: label="Address", icon="house", placement="sidebar"
	SideAddress() AddressesPage
	// SideCategory @ui: label="Category", icon="tags", placement="sidebar"
	SideCategory() CategoriesPage
	// SideCity @ui: label="City", icon="building", placement="sidebar"
	SideCity() CitiesPage
	// SideCountry @ui: label="Country", icon="globe", placement="sidebar"
	SideCountry() CountriesPage
	// SideCustomer @ui: label="Customer", icon="person-check", placement="sidebar"
	SideCustomer() CustomersPage
	// SideFilm @ui: label="Film", icon="film", placement="sidebar"
	SideFilm() FilmsPage
	// SideInventory @ui: label="Inventory", icon="box-seam", placement="sidebar"
	SideInventory() InventoriesPage
	// SideLanguage @ui: label="Language", icon="translate", placement="sidebar"
	SideLanguage() LanguagesPage
	// SidePayment @ui: label="Payment", icon="credit-card", placement="sidebar"
	SidePayment() PaymentsPage
	// SideRental @ui: label="Rental", icon="calendar-check", placement="sidebar"
	SideRental() RentalsPage
	// SideStaff @ui: label="Staff", icon="person-badge", placement="sidebar"
	SideStaff() StaffPage
	// SideStore @ui: label="Store", icon="shop", placement="sidebar"
	SideStore() StoresPage
	// SideWatchlist @ui: label="Watchlist", icon="bookmark-star", placement="sidebar"
	SideWatchlist() WatchlistsPage
	// SideFilmReview @ui: label="Film Review", icon="star-half", placement="sidebar"
	SideFilmReview() FilmReviewsPage
	// SideHold @ui: label="Hold", icon="hourglass-split", placement="sidebar"
	SideHold() HoldsPage
	// SideFeeAdjustment @ui: label="Fee Adjustment", icon="receipt-cutoff", placement="sidebar"
	SideFeeAdjustment() FeeAdjustmentsPage
	// SideStorePolicy @ui: label="Store Policy", icon="sliders", placement="sidebar"
	SideStorePolicy() StorePoliciesPage

	// Admin @ui: label="Admin", icon="gear"
	Admin() AdminPage
}

// AdminPage is record maintenance: the facts the rules compute from the data, then the type lists.
//
// AdminPage @ui: route="/dvd/admin", title="Admin"
// AdminPage @xyz: value="Q = Blank"
// AdminPage @xyz: value="PageNum = 1"
// AdminPage @xyz: value="Segment = Blank"
// AdminPage @xyz: value="From = Blank"
// AdminPage @xyz: value="To = Blank"
// AdminPage @xyz: value="Facts = [{Key: 'copies', Label: 'Copies', Value: format('%d', len(Copies))}, {Key: 'in_stock', Label: 'Copies on the shelf', Value: format('%d', len(StockIDs))}, {Key: 'open_rentals', Label: 'Open rentals', Value: format('%d', len(OpenRentals))}, {Key: 'overdue', Label: 'Overdue', Value: format('%d', len(Overdue))}, {Key: 'lost', Label: 'Lost (charged at replacement)', Value: format('%d', len(LostRentals))}, {Key: 'unpaid', Label: 'Rentals without a payment', Value: format('%d', len(Rentals) - len(PaidByRental))}, {Key: 'revenue', Label: 'Revenue', Value: Money(sum(map(Payments, .Amount)))}, {Key: 'payments', Label: 'Payments', Value: format('%d', len(Payments))}, {Key: 'customers_active', Label: 'Active customers', Value: format('%d', count(Customers, .Active))}, {Key: 'reviews', Label: 'Reviews', Value: format('%d', len(table(FilmReview)))}, {Key: 'rewards_month', Label: 'Rewards month', Value: format('%d', RewardsMonth)}, {Key: 'rewards', Label: 'Rewards customers (7 payments, $20)', Value: format('%d', len(RewardsReport(7, 20.0)))}]"
// AdminPage @xyz: value="Stores = map(SalesByStore, ({Label: format('Store %d (%s)', .StoreID, .Manager), Value: Money(.Total)}))"
// AdminPage @xyz: value="Staff = map(SalesByStaff, ({Label: .Name, Value: Money(.Total)}))"
// AdminPage @xyz: value="TopCategories = map(take(SalesByFilmCategory, 3), ({Label: .Category, Value: Money(.Total)}))"
// AdminPage @xyz: value="Actors = map(take(TopActors, 2), ({Label: .Name, Value: format('%d films', .Films)}))"
// AdminPage @xyz: value="Spenders = map(take(TopCustomers, 2), ({Label: .Name, Value: Money(.Total)}))"
// AdminPage @xyz: value="Rented = map(take(MostRented, 3), ({Label: .Title, Value: format('%d rentals', .Rentals)}))"
// AdminPage @xyz: value="Boards = [{Name: 'stores', Title: 'Sales by store', Rows: Stores}, {Name: 'staff', Title: 'Sales by staff', Rows: Staff}, {Name: 'categories', Title: 'Top categories', Rows: TopCategories}, {Name: 'actors', Title: 'Most films', Rows: Actors}, {Name: 'customers', Title: 'Top customers', Rows: Spenders}, {Name: 'rented', Title: 'Most rented', Rows: Rented}]"
type AdminPage interface {
	// Home @ui: label="Home", icon="house"
	Home() HomePage
	// Customer @ui: label="Customer app", icon="collection-play"
	Customer(Q) WhoPage
	// Rentals @ui: label="Rentals", icon="calendar-check"
	Rentals() RentalsPage
	// Customers @ui: label="Customers", icon="person-check"
	Customers() CustomersPage
	// Films @ui: label="Films", icon="film"
	Films() FilmsPage
	// Inventory @ui: label="Inventory", icon="box-seam"
	Inventory() InventoriesPage
	// Payments @ui: label="Payments", icon="credit-card"
	Payments() PaymentsPage
	// Watchlists @ui: label="Watchlists", icon="bookmark-star"
	Watchlists() WatchlistsPage
	// Reviews @ui: label="Reviews", icon="star-half"
	Reviews() FilmReviewsPage
	// Holds @ui: label="Holds", icon="hourglass-split"
	Holds() HoldsPage
	// FeeAdjustments @ui: label="Fee adjustments", icon="receipt-cutoff"
	FeeAdjustments() FeeAdjustmentsPage
	// Policies @ui: label="Store policies", icon="sliders"
	Policies() StorePoliciesPage
	// Counter @ui: label="Counter", icon="upc-scan", args="1,,1"
	Counter(StoreID, Q, PageNum) CounterPage
	// Store @ui: label="Store manager", icon="shop", args="1,0"
	Store(StoreID, HoldID) StorePage
	// Catalog @ui: label="Catalogue", icon="collection", args="0,1,0"
	Catalog(FilmID, StoreID, InventoryID) CatalogPage
	// Insights @ui: label="Insights", icon="graph-up", args=",,0"
	Insights(From, To, StoreID) InsightsPage
	// CustomerList @ui: label="Customers & marketing", icon="people"
	CustomerList(Segment, Q, PageNum) MarketingPage
}

// The customer app (Section 6.2): "Sakila+". Identity is explicit state: a demo profile picked on WhoPage
// travels as customer_id={customer_id}. Pages that link to search carry Q and PageNum values so the links bind.

// WhoPage @ui: route="/dvd/who?q={q}", title="Who's renting?"
// WhoPage @xyz: value="Profiles = map(DemoIDs, Profile(#))"
// WhoPage @xyz: value="Matches = map(take(filter(Customers, Q != Blank and contains(lower(.FirstName + ' ' + .LastName), lower(trim(Q)))), 12), Profile(.CustomerID))"
type WhoPage interface {
	// Pick @ui: label="Pick this profile", placement="row"
	Pick(CustomerID) BrowsePage
	// Home @ui: label="Home", icon="house"
	Home() HomePage
}

// BrowsePage @ui: route="/dvd/browse?customer_id={customer_id}", title="Browse"
// BrowsePage @xyz: guard="CustomerID in CustomerIDs", refuse="404:no customer {CustomerID}: pick a demo profile"
// BrowsePage @xyz: value="Q = Blank"
// BrowsePage @xyz: value="PageNum = 1"
// BrowsePage @xyz: value="Me = Profile(CustomerID)"
// BrowsePage @xyz: value="Hero = Card(HeroID(CustomerID), CustomerID, CustStore(CustomerID), 'Top 10')"
// BrowsePage @xyz: value="HeroText = first(filter(Films, .FilmID == HeroID(CustomerID))).Description"
// BrowsePage @xyz: value="Shelves = filter(concat(FixedShelves(CustomerID), CategoryShelves(CustomerID)), len(.Cards) > 0)"
type BrowsePage interface {
	// Film @ui: label="Open film", placement="row"
	Film(FilmID, CustomerID) FilmPage
	// Who @ui: label="Switch profile", icon="people"
	Who(Q) WhoPage
	// Browse @ui: label="Browse", icon="collection-play"
	Browse(CustomerID) BrowsePage
	// Search @ui: label="Search", icon="search"
	Search(Q, CustomerID, PageNum) SearchPage
	// Me @ui: label="My rentals", icon="person-circle"
	Me(CustomerID, PageNum) MyRentalsPage
}

// FilmPage @ui: route="/dvd/film/{film_id}?customer_id={customer_id}", title="Film"
// FilmPage @xyz: guard="FilmID in FilmIDs", refuse="404:no film {FilmID}"
// FilmPage @xyz: guard="CustomerID in CustomerIDs", refuse="404:no customer {CustomerID}: pick a demo profile"
// FilmPage @xyz: value="Q = Blank"
// FilmPage @xyz: value="PageNum = 1"
// FilmPage @xyz: value="Store = CustStore(CustomerID)"
// FilmPage @xyz: value="Poster = Card(FilmID, CustomerID, Store, Blank)"
// FilmPage @xyz: value="Info = let f = first(filter(Films, .FilmID == FilmID)); ({Description: f.Description, Year: f.ReleaseYear, Days: f.RentalDuration, Rate: Money(f.RentalRate), Replacement: Money(f.ReplacementCost), Features: filter(map(split(trim(f.SpecialFeatures, '{}'), ','), trim(#, '\x22')), # != Blank), Actors: FilmRow(FilmID).Actors})"
// FilmPage @xyz: value="Cast = map(filter(FilmActors, .L.FilmID == FilmID), ({ActorID: .R.ActorID, CustomerID: CustomerID, Name: .R.FirstName + ' ' + .R.LastName}))"
// FilmPage @xyz: value="Availability = map(sort_by(table(Store), .StoreID), (let s = .StoreID; ({StoreID: s, OnShelf: len(FilmInStock(FilmID, s)), Copies: count(CopyFacts, .FilmID == FilmID and .StoreID == s and !.Retired), NextDue: NextDue(FilmID, s), Mine: s == Store})))"
// FilmPage @xyz: value="CanHold = len(FilmInStock(FilmID, Store)) == 0"
// FilmPage @xyz: value="MyReviews = filter(table(FilmReview), .FilmID == FilmID)"
// FilmPage @xyz: value="Rating = len(MyReviews) > 0 ? format('%.1f', float(sum(MyReviews, .Stars)) / float(len(MyReviews))) : 'no reviews yet'"
// FilmPage @xyz: value="Reviews = map(take(sort_by(MyReviews, .CreatedAt, true), 8), ({Name: CustomerName(.CustomerID), Stars: .Stars, Body: .Body, When: format_date(.CreatedAt)}))"
// FilmPage @xyz: value="Rented = FilmID in MyFilms(CustomerID)"
// FilmPage @xyz: value="Reviewed = any(MyReviews, .CustomerID == CustomerID)"
// FilmPage @xyz: value="WatchlistID = sum(map(filter(table(Watchlist), .CustomerID == CustomerID and .FilmID == FilmID and .Active), .WatchlistID))"
// FilmPage @xyz: value="OnList = WatchlistID > 0"
// FilmPage @xyz: value="MoreLike = map(MoreLikeIDs(FilmID), Card(#, CustomerID, Store, Blank))"
type FilmPage interface {
	// Film @ui: label="Open film", placement="row"
	Film(FilmID, CustomerID) FilmPage
	// Actor @ui: label="Actor", placement="row"
	Actor(ActorID, CustomerID) ActorPage
	// Who @ui: label="Switch profile", icon="people"
	Who(Q) WhoPage
	// Browse @ui: label="Browse", icon="collection-play"
	Browse(CustomerID) BrowsePage
	// Search @ui: label="Search", icon="search"
	Search(Q, CustomerID, PageNum) SearchPage
	// Me @ui: label="My rentals", icon="person-circle"
	Me(CustomerID, PageNum) MyRentalsPage

	// Watch @ui: label="Add to my list", icon="plus-lg", action="watch", entity="watchlist"
	// Watch @xyz: guard="exists(Customer)", refuse="404:no customer {CustomerID}"
	// Watch @xyz: guard="exists(Film)", refuse="404:no film {FilmID}"
	// Watch @xyz: guard="!any(Customer.Watchlists, .FilmID == FilmID and .Active)", refuse="409:{Film.Title} is already on your list"
	// Watch @xyz: create="Watchlist(CustomerID = Input.CustomerID, FilmID = Input.FilmID, AddedAt = now(), Active = true, LastUpdate = now())"
	Watch(FilmID, CustomerID) FilmPage
	// Unwatch reads the list entry's key from the page's watchlist_id field (a move into FilmPage binds only
	// FilmID and CustomerID).
	// Unwatch @ui: label="Remove from my list", icon="check-lg", action="unwatch", entity="watchlist"
	// Unwatch @xyz: guard="Active", refuse="409:{Film.Title} is not on your list"
	// Unwatch @xyz: set="Active = false; LastUpdate = now()"
	Unwatch(FilmID, CustomerID) FilmPage
	// PlaceHold @ui: label="Place a hold", icon="hourglass-split", action="hold", entity="hold"
	// PlaceHold @xyz: guard="exists(Customer)", refuse="404:no customer {CustomerID}"
	// PlaceHold @xyz: guard="exists(Film)", refuse="404:no film {FilmID}"
	// PlaceHold @xyz: guard="StoreID == Customer.StoreID", refuse="400:holds are placed at your own store, store {Customer.StoreID}"
	// PlaceHold @xyz: guard="!any(Film.Inventories, .StoreID == StoreID and !.Retired and !any(.Rentals, .ReturnDate == nil))", refuse="409:{Film.Title} is on the shelf at store {StoreID}: rent it instead"
	// PlaceHold @xyz: guard="!any(Customer.Holds, .FilmID == FilmID and (.Status == 'waiting' or .Status == 'ready'))", refuse="409:you already have a hold on {Film.Title}"
	// PlaceHold @xyz: create="Hold(CustomerID = Input.CustomerID, FilmID = Input.FilmID, StoreID = Input.StoreID, Status = 'waiting', PlacedAt = now(), LastUpdate = now())"
	PlaceHold(FilmID, CustomerID) FilmPage
	// Review @ui: label="Post review", icon="star", action="review", entity="film_review"
	// Review @xyz: guard="Stars >= 1 and Stars <= 5", refuse="400:give the film 1 to 5 stars"
	// Review @xyz: guard="exists(Customer) and exists(Film)", refuse="404:no customer {CustomerID} or film {FilmID}"
	// Review @xyz: guard="any(Customer.Rentals, .Inventory.FilmID == FilmID)", refuse="403:rent {Film.Title} before reviewing it"
	// Review @xyz: guard="!any(Film.Reviews, .CustomerID == CustomerID)", refuse="409:you already reviewed {Film.Title}"
	// Review @xyz: create="FilmReview(CustomerID = Input.CustomerID, FilmID = Input.FilmID, Stars = Input.Stars, Body = Input.Body, CreatedAt = now(), LastUpdate = now())"
	Review(FilmID, CustomerID) FilmPage
}

// ActorPage @ui: route="/dvd/actor/{actor_id}?customer_id={customer_id}", title="Actor"
// ActorPage @xyz: guard="ActorID in ActorIDs", refuse="404:no actor {ActorID}"
// ActorPage @xyz: value="Q = Blank"
// ActorPage @xyz: value="PageNum = 1"
// ActorPage @xyz: value="Name = ActorName(ActorID)"
// ActorPage @xyz: value="Store = CustStore(CustomerID)"
// ActorPage @xyz: value="Info = ActorInfo(ActorID)"
// ActorPage @xyz: value="Filmography = map(distinct(map(Info, .Category)), (let k = #; ({Category: k, Cards: map(filter(Info, .Category == k), Card(.FilmID, CustomerID, Store, Blank))})))"
// ActorPage @xyz: value="FilmCount = len(Info)"
// ActorPage @xyz: value="RentalCount = count(RentalFacts, .FilmID in ActorFilmIDs(ActorID))"
// ActorPage @xyz: value="Revenue = Money(sum(filter(RevenueFacts, .FilmID in ActorFilmIDs(ActorID)), .Amount))"
// ActorPage @xyz: value="CoStars = map(take(sort_by(group(filter(table(FilmActor), .FilmID in ActorFilmIDs(ActorID) and .ActorID != ActorID), .ActorID, 1.0), .Obs, true), 8), ({ActorID: .Key, CustomerID: CustomerID, Name: ActorName(.Key), Shared: .Obs}))"
type ActorPage interface {
	// Film @ui: label="Open film", placement="row"
	Film(FilmID, CustomerID) FilmPage
	// Actor @ui: label="Actor", placement="row"
	Actor(ActorID, CustomerID) ActorPage
	// Who @ui: label="Switch profile", icon="people"
	Who(Q) WhoPage
	// Browse @ui: label="Browse", icon="collection-play"
	Browse(CustomerID) BrowsePage
	// Search @ui: label="Search", icon="search"
	Search(Q, CustomerID, PageNum) SearchPage
	// Me @ui: label="My rentals", icon="person-circle"
	Me(CustomerID, PageNum) MyRentalsPage
}

// SearchPage @ui: route="/dvd/search?q={q}&customer_id={customer_id}&page_num={page_num}", title="Search"
// SearchPage @xyz: value="PageNo = max(PageNum, 1)"
// SearchPage @xyz: value="Store = CustStore(CustomerID)"
// SearchPage @xyz: value="Results = Hits(Q)"
// SearchPage @xyz: value="Total = len(Results)"
// SearchPage @xyz: value="Pages = PageCount(Total, 24)"
// SearchPage @xyz: value="Shown = map(take(drop(Results, (PageNo - 1) * 24), 24), Card(.FilmID, CustomerID, Store, Blank))"
// SearchPage @xyz: value="PrevPage = max(PageNo - 1, 1)"
// SearchPage @xyz: value="NextPage = min(PageNo + 1, Pages)"
// SearchPage @xyz: value="PrevLink = {Q: Q, CustomerID: CustomerID, PageNum: PrevPage}"
// SearchPage @xyz: value="NextLink = {Q: Q, CustomerID: CustomerID, PageNum: NextPage}"
// SearchPage @xyz: value="Base = Total > 0 ? Results : SearchText"
// SearchPage @xyz: value="Facets = [{Name: 'Category', Chips: map(group(Base, .Category, 1.0), ({Label: .Key, Count: .Obs, Q: lower(.Key), CustomerID: CustomerID, PageNum: 1}))}, {Name: 'Rating', Chips: map(group(Base, .Rating, 1.0), ({Label: .Key, Count: .Obs, Q: lower(.Key), CustomerID: CustomerID, PageNum: 1}))}, {Name: 'Length', Chips: map(group(Base, Band(.Length), 1.0), ({Label: .Key, Count: .Obs, Q: Q, CustomerID: CustomerID, PageNum: 1}))}, {Name: 'First letter', Chips: map(group(Base, first(split(.Title, Blank)), 1.0), ({Label: .Key, Count: .Obs, Q: Q, CustomerID: CustomerID, PageNum: 1}))}]"
type SearchPage interface {
	// Film @ui: label="Open film", placement="row"
	Film(FilmID, CustomerID) FilmPage
	// Chip @ui: label="Search this", placement="row"
	Chip(Q, CustomerID, PageNum) SearchPage
	// Prev @ui: label="Previous", icon="chevron-left"
	Prev(Q, CustomerID, PageNum) SearchPage
	// Next @ui: label="Next", icon="chevron-right"
	Next(Q, CustomerID, PageNum) SearchPage
	// Who @ui: label="Switch profile", icon="people"
	Who(Q) WhoPage
	// Browse @ui: label="Browse", icon="collection-play"
	Browse(CustomerID) BrowsePage
	// Search @ui: label="Search", icon="search"
	Search(Q, CustomerID, PageNum) SearchPage
	// Me @ui: label="My rentals", icon="person-circle", args=",1"
	Me(CustomerID, PageNum) MyRentalsPage
}

// MyRentalsPage @ui: route="/dvd/me/{customer_id}?page_num={page_num}", title="My rentals"
// MyRentalsPage @xyz: guard="CustomerID in CustomerIDs", refuse="404:no customer {CustomerID}: pick a demo profile"
// MyRentalsPage @xyz: value="Q = Blank"
// MyRentalsPage @xyz: value="PageNo = max(PageNum, 1)"
// MyRentalsPage @xyz: value="Me = Profile(CustomerID)"
// MyRentalsPage @xyz: value="Mine = MyRentals(CustomerID)"
// MyRentalsPage @xyz: value="OpenNow = map(filter(Mine, .Open), ({FilmID: .FilmID, CustomerID: CustomerID, Title: FilmTitle(.FilmID), Due: format_date(.DueDate), Overdue: StoreNow > .DueDate, DaysLate: max(0, days_between(.DueDate, StoreNow)), StoreID: .StoreID}))"
// MyRentalsPage @xyz: value="Pages = PageCount(len(Mine), 20)"
// MyRentalsPage @xyz: value="History = map(take(drop(Mine, (PageNo - 1) * 20), 20), ({FilmID: .FilmID, CustomerID: CustomerID, Title: FilmTitle(.FilmID), Rented: format_date(.RentalDate), Days: .ReturnDays, Open: .Open, Paid: Money(PaidFor(.RentalID))}))"
// MyRentalsPage @xyz: value="PrevPage = max(PageNo - 1, 1)"
// MyRentalsPage @xyz: value="NextPage = min(PageNo + 1, Pages)"
// MyRentalsPage @xyz: value="PrevLink = {CustomerID: CustomerID, PageNum: PrevPage}"
// MyRentalsPage @xyz: value="NextLink = {CustomerID: CustomerID, PageNum: NextPage}"
// MyRentalsPage @xyz: value="Spend = Money(Paid(CustomerID))"
// MyRentalsPage @xyz: value="Owes = Money(Balance(CustomerID))"
// MyRentalsPage @xyz: value="Rewarded = CustomerID in map(RewardsReport(7, 20.0), .Key)"
// MyRentalsPage @xyz: value="RewardsMonthText = let t = first(filter(Payments, YM(.PaymentDate) == RewardsMonth)).PaymentDate; format('%d-%s%d', year(t), month(t) < 10 ? '0' : Blank, month(t))"
// MyRentalsPage @xyz: value="Watchlist = map(filter(table(Watchlist), .CustomerID == CustomerID and .Active), ({FilmID: .FilmID, CustomerID: CustomerID, Title: FilmTitle(.FilmID), Added: format_date(.AddedAt)}))"
// MyRentalsPage @xyz: value="Holds = map(filter(table(Hold), .CustomerID == CustomerID), ({FilmID: .FilmID, CustomerID: CustomerID, Title: FilmTitle(.FilmID), Status: .Status, StoreID: .StoreID, Placed: format_date(.PlacedAt)}))"
type MyRentalsPage interface {
	// Film @ui: label="Open film", placement="row"
	Film(FilmID, CustomerID) FilmPage
	// Prev @ui: label="Newer", icon="chevron-left"
	Prev(CustomerID, PageNum) MyRentalsPage
	// Next @ui: label="Older", icon="chevron-right"
	Next(CustomerID, PageNum) MyRentalsPage
	// Who @ui: label="Switch profile", icon="people"
	Who(Q) WhoPage
	// Browse @ui: label="Browse", icon="collection-play"
	Browse(CustomerID) BrowsePage
	// Search @ui: label="Search", icon="search", args=",,1"
	Search(Q, CustomerID, PageNum) SearchPage
	// Watch @ui: label="Watch card", icon="smartwatch"
	Watch(CustomerID) WatchPage
}

// WatchPage @ui: route="/dvd/watch/{customer_id}", title="Due back"
// WatchPage @xyz: guard="CustomerID in CustomerIDs", refuse="404:no customer {CustomerID}"
// WatchPage @xyz: value="Open = sort_by(filter(MyRentals(CustomerID), .Open), .DueDate)"
// WatchPage @xyz: value="HasOpen = len(Open) > 0"
// WatchPage @xyz: value="NextTitle = HasOpen ? FilmTitle(first(Open).FilmID) : 'Nothing out'"
// WatchPage @xyz: value="DaysLeft = HasOpen ? days_between(StoreNow, first(Open).DueDate) : 0"
// WatchPage @xyz: value="Owes = Money(Balance(CustomerID))"
type WatchPage interface {
	// Me @ui: label="My rentals", icon="person-circle", args=",1"
	Me(CustomerID, PageNum) MyRentalsPage
}

// The counter (Section 6.3): the clerk picks a store, finds the customer, then works on one screen. Identity
// is explicit state, like the customer app's: store_id, and the customer in the route. The record a move
// acts on (the copy checked out, the rental returned or paid) travels as page state, so every incoming move
// passes it (0 for none) and the page shows its receipt.

// CounterPage @ui: route="/dvd/counter?store_id={store_id}&q={q}&page_num={page_num}", title="Counter"
// CounterPage @xyz: guard="StoreID in StoreIDs", refuse="404:no store {StoreID}: the counter serves store 1 or 2"
// CounterPage @xyz: value="HoldID = 0"
// CounterPage @xyz: value="PageNo = max(PageNum, 1)"
// CounterPage @xyz: value="Stores = map(sort_by(table(Store), .StoreID), ({StoreID: .StoreID, Q: Blank, PageNum: 1, Manager: StaffName(.ManagerStaffID), Current: .StoreID == StoreID}))"
// CounterPage @xyz: value="Facts = [{Key: 'out_today', Label: 'Rentals out today', Value: format('%d', count(RentalFacts, .StoreID == StoreID and .RentalDate >= Today))}, {Key: 'in_today', Label: 'Returns in today', Value: format('%d', count(join(filter(Rentals, .ReturnDate != nil and (.ReturnDate ?? StoreNow) >= Today), CopyFacts, .InventoryID, .InventoryID), .R.StoreID == StoreID))}, {Key: 'cash_today', Label: 'Cash taken today', Value: Money(sum(map(filter(join(filter(Payments, .PaymentDate >= Today), table(Staff), .StaffID, .StaffID), .R.StoreID == StoreID), .L.Amount)))}, {Key: 'open', Label: 'Out now', Value: format('%d', count(OpenRentals, .StoreID == StoreID))}, {Key: 'overdue', Label: 'Overdue', Value: format('%d', count(Overdue, .StoreID == StoreID))}]"
// CounterPage @xyz: value="Found = CustHits(Q)"
// CounterPage @xyz: value="Total = len(Found)"
// CounterPage @xyz: value="Pages = PageCount(Total, 20)"
// CounterPage @xyz: value="Shown = map(take(drop(Found, (PageNo - 1) * 20), 20), CounterRow(.CustomerID, StoreID, Q))"
// CounterPage @xyz: value="Collect = map(take(distinct(map(sort_by(filter(Overdue, .StoreID == StoreID), .DueDate), .CustomerID)), 12), CounterRow(#, StoreID, Q))"
// CounterPage @xyz: value="PrevLink = {StoreID: StoreID, Q: Q, PageNum: max(PageNo - 1, 1)}"
// CounterPage @xyz: value="NextLink = {StoreID: StoreID, Q: Q, PageNum: min(PageNo + 1, Pages)}"
type CounterPage interface {
	// Serve @ui: label="Serve", placement="row"
	Serve(StoreID, CustomerID, Q, InventoryID, RentalID) CounterCustomerPage
	// Switch @ui: label="Switch store", placement="row"
	Switch(StoreID, Q, PageNum) CounterPage
	// Prev @ui: label="Previous", icon="chevron-left"
	Prev(StoreID, Q, PageNum) CounterPage
	// Next @ui: label="Next", icon="chevron-right"
	Next(StoreID, Q, PageNum) CounterPage
	// Store @ui: label="Store manager", icon="shop"
	Store(StoreID, HoldID) StorePage
	// Admin @ui: label="Admin", icon="gear"
	Admin() AdminPage
}

// CounterCustomerPage is the clerk's one screen for a customer: balance, rentals with their Return, Take
// payment, Waive and Charge lost buttons, the film picker with a Check out button per copy on the shelf, and
// the receipt of the record the last move acted on. The page posts every [data-field]: staff_id (the clerk),
// amount and reason; each move reads only what it needs.
//
// CounterCustomerPage @ui: route="/dvd/counter/{store_id}/customer/{customer_id}?q={q}&inventory_id={inventory_id}&rental_id={rental_id}", title="Counter"
// CounterCustomerPage @xyz: guard="StoreID in StoreIDs", refuse="404:no store {StoreID}"
// CounterCustomerPage @xyz: guard="CustomerID in CustomerIDs", refuse="404:no customer {CustomerID}"
// CounterCustomerPage @xyz: value="HoldID = 0"
// CounterCustomerPage @xyz: value="Back = {StoreID: StoreID, Q: Blank, PageNum: 1}"
// CounterCustomerPage @xyz: value="Me = CounterRow(CustomerID, StoreID, Q)"
// CounterCustomerPage @xyz: value="Owes = Balance(CustomerID)"
// CounterCustomerPage @xyz: value="OwesText = Money(Owes)"
// CounterCustomerPage @xyz: value="Limit = Money(MaxBalance(StoreID))"
// CounterCustomerPage @xyz: value="OpenLimit = MaxOpen(StoreID)"
// CounterCustomerPage @xyz: value="Clerks = filter(StaffList, .StoreID == StoreID)"
// CounterCustomerPage @xyz: value="Mine = MyRentals(CustomerID)"
// CounterCustomerPage @xyz: value="Rows = map(concat(filter(Mine, .Open), take(filter(Mine, !.Open), 12)), (let paid = PaidFor(.RentalID); let late = LateOf(.RentalID); let lost = LostOf(.RentalID); let owed = round((.Rate + late + lost + AdjFor(.RentalID) - paid) * 100) / 100; ({RentalID: .RentalID, StoreID: StoreID, CustomerID: CustomerID, Q: Q, InventoryID: .InventoryID, Title: FilmTitle(.FilmID), CopyStore: .StoreID, Here: .StoreID == StoreID, Open: .Open, Rented: format_date(.RentalDate), Due: format_date(.DueDate), Overdue: .Open and StoreNow > .DueDate, Late: late, LateText: Money(late), Lost: lost > 0.0, LostText: Money(.Replacement), Replacement: .Replacement, Charged: lost > 0.0 and paid >= .Replacement, Paid: Money(paid), Owed: owed, OwedText: Money(owed)})))"
// CounterCustomerPage @xyz: value="Picker = map(take(filter(FilmList, trim(Q) != Blank and contains(lower(.Title), lower(trim(Q)))), 8), (let f = .FilmID; ({FilmID: f, Title: .Title, Rate: Money(.Price), Rating: .Rating, Copies: map(FilmInStock(f, StoreID), ({InventoryID: #, StoreID: StoreID, CustomerID: CustomerID, Q: Q, RentalID: 0}))})))"
// CounterCustomerPage @xyz: value="ReceiptID = RentalID > 0 ? RentalID : (InventoryID > 0 ? max(concat([0], map(filter(Rentals, .InventoryID == InventoryID and .CustomerID == CustomerID), .RentalID))) : 0)"
// CounterCustomerPage @xyz: value="Receipt = map(filter(RentalFacts, .RentalID == ReceiptID), ({RentalID: .RentalID, StoreID: StoreID, CustomerID: CustomerID, Q: Q, InventoryID: .InventoryID, Title: FilmTitle(.FilmID), Copy: .InventoryID, CopyStore: .StoreID, Rented: format_date(.RentalDate), Due: format_date(.DueDate), Open: .Open, Rate: Money(.Rate), Late: Money(LateOf(.RentalID)), Adjusted: Money(AdjFor(.RentalID)), Paid: Money(PaidFor(.RentalID)), Clerk: StaffName(.StaffID), Payments: map(filter(Payments, .RentalID == ReceiptID), ({When: format_date(.PaymentDate), Amount: Money(.Amount)}))}))"
type CounterCustomerPage interface {
	// Counter @ui: label="Counter", icon="upc-scan"
	Counter(StoreID, Q, PageNum) CounterPage
	// Store @ui: label="Store manager", icon="shop"
	Store(StoreID, HoldID) StorePage

	// CheckOut @ui: label="Check out", icon="box-arrow-right", action="check_out", entity="rental"
	// CheckOut @xyz: create="Rental(InventoryID = Input.InventoryID, CustomerID = Input.CustomerID, StaffID = Input.StaffID, RentalDate = now(), LastUpdate = now())"
	// CheckOut @xyz: guard="exists(Inventory)", refuse="404:no copy {InventoryID}"
	// CheckOut @xyz: guard="exists(Customer)", refuse="404:no customer {CustomerID}"
	// CheckOut @xyz: guard="exists(Staff)", refuse="400:pick the clerk serving (staff {StaffID} does not exist)"
	// CheckOut @xyz: guard="Staff.StoreID == Inventory.StoreID", refuse="409:copy {InventoryID} belongs to store {Inventory.StoreID}, not this counter"
	// CheckOut @xyz: guard="!Inventory.Retired", refuse="409:copy {InventoryID} is retired"
	// CheckOut @xyz: guard="!any(Inventory.Rentals, .ReturnDate == nil)", refuse="409:copy {InventoryID} of {Inventory.Film.Title} is already out"
	// CheckOut @xyz: guard="Customer.Active", refuse="403:{Customer.FirstName} {Customer.LastName} is not an active customer"
	// CheckOut @xyz: guard="!any(Customer.Rentals, .ReturnDate == nil and days_between(.RentalDate, now()) - .Inventory.Film.RentalDuration > .Inventory.Film.RentalDuration + sum(.Inventory.Store.Policies, .LostAfterExtraDays))", refuse="403:{Customer.FirstName} {Customer.LastName} has a lost rental: settle it first"
	// CheckOut @xyz: guard="count(Customer.Rentals, .ReturnDate == nil) < sum(Inventory.Store.Policies, .MaxOpenRentals)", refuse="403:{Customer.FirstName} {Customer.LastName} already has the most rentals out the store allows"
	// CheckOut @xyz: guard="sum(Customer.Rentals, .Inventory.Film.RentalRate + float(max(0, days_between(.RentalDate, .ReturnDate ?? now()) - .Inventory.Film.RentalDuration)) * sum(.Inventory.Store.Policies, .LateFeePerDay) + (.ReturnDate == nil and days_between(.RentalDate, now()) - .Inventory.Film.RentalDuration > .Inventory.Film.RentalDuration + sum(.Inventory.Store.Policies, .LostAfterExtraDays) ? .Inventory.Film.ReplacementCost : 0.0) + sum(.FeeAdjustments, .Amount)) - sum(Customer.Payments, .Amount) < sum(Inventory.Store.Policies, .MaxBalance)", refuse="403:{Customer.FirstName} {Customer.LastName} owes more than the store's limit: take a payment first"
	CheckOut(StoreID, CustomerID, Q, InventoryID, RentalID) CounterCustomerPage
	// Return @ui: label="Return", icon="box-arrow-in-left", action="return", entity="rental"
	// Return @xyz: guard="ReturnDate == nil", refuse="409:rental {RentalID} of {Inventory.Film.Title} was already returned"
	// Return @xyz: set="ReturnDate = now(); LastUpdate = now()"
	Return(StoreID, CustomerID, Q, InventoryID, RentalID) CounterCustomerPage
	// TakePayment @ui: label="Take payment", icon="cash-coin", action="take", entity="payment"
	// TakePayment @xyz: create="Payment(CustomerID = Input.CustomerID, StaffID = Input.StaffID, RentalID = Input.RentalID, Amount = Input.Amount, PaymentDate = now(), LastUpdate = now())"
	// TakePayment @xyz: guard="Amount > 0", refuse="400:a payment is more than $0"
	// TakePayment @xyz: guard="exists(Rental) and exists(Customer)", refuse="404:no rental {RentalID} for customer {CustomerID}"
	// TakePayment @xyz: guard="Rental.CustomerID == CustomerID", refuse="400:rental {RentalID} is not {Customer.FirstName} {Customer.LastName}'s"
	// TakePayment @xyz: guard="exists(Staff)", refuse="400:pick the clerk serving (staff {StaffID} does not exist)"
	// TakePayment @xyz: guard="Amount <= sum(Customer.Rentals, .Inventory.Film.RentalRate + float(max(0, days_between(.RentalDate, .ReturnDate ?? now()) - .Inventory.Film.RentalDuration)) * sum(.Inventory.Store.Policies, .LateFeePerDay) + (.ReturnDate == nil and days_between(.RentalDate, now()) - .Inventory.Film.RentalDuration > .Inventory.Film.RentalDuration + sum(.Inventory.Store.Policies, .LostAfterExtraDays) ? .Inventory.Film.ReplacementCost : 0.0) + sum(.FeeAdjustments, .Amount)) - sum(Customer.Payments, .Amount) + 0.01", refuse="409:{Amount} is more than {Customer.FirstName} {Customer.LastName}'s balance"
	TakePayment(StoreID, CustomerID, Q, InventoryID, RentalID) CounterCustomerPage
	// ChargeLost takes the replacement cost of a lost copy, which the balance already counts.
	// ChargeLost @ui: label="Charge lost", icon="exclamation-octagon", action="charge_lost", entity="payment"
	// ChargeLost @xyz: create="Payment(CustomerID = Input.CustomerID, StaffID = Input.StaffID, RentalID = Input.RentalID, Amount = Input.Amount, PaymentDate = now(), LastUpdate = now())"
	// ChargeLost @xyz: guard="exists(Rental) and exists(Staff)", refuse="404:no rental {RentalID} or clerk {StaffID}"
	// ChargeLost @xyz: guard="Rental.ReturnDate == nil and days_between(Rental.RentalDate, now()) - Rental.Inventory.Film.RentalDuration > Rental.Inventory.Film.RentalDuration + sum(Rental.Inventory.Store.Policies, .LostAfterExtraDays)", refuse="409:rental {RentalID} is not lost"
	// ChargeLost @xyz: guard="!any(Rental.Payments, .Amount >= Rental.Inventory.Film.ReplacementCost)", refuse="409:the lost copy of {Rental.Inventory.Film.Title} is already charged"
	// ChargeLost @xyz: guard="Amount == Rental.Inventory.Film.ReplacementCost", refuse="400:the lost charge is the replacement cost, {Rental.Inventory.Film.ReplacementCost}"
	ChargeLost(StoreID, CustomerID, Q, InventoryID, RentalID) CounterCustomerPage
	// WaiveFee records a negative fee adjustment of at most the rental's late fee still standing.
	// WaiveFee @ui: label="Waive", icon="eraser", action="waive", entity="fee_adjustment"
	// WaiveFee @xyz: create="FeeAdjustment(RentalID = Input.RentalID, StaffID = Input.StaffID, Amount = -Input.Amount, Reason = Input.Reason, CreatedAt = now(), LastUpdate = now())"
	// WaiveFee @xyz: guard="exists(Rental) and exists(Staff)", refuse="404:no rental {RentalID} or clerk {StaffID}"
	// WaiveFee @xyz: guard="Amount < 0", refuse="400:waive an amount over $0"
	// WaiveFee @xyz: guard="trim(Reason) != ''", refuse="400:give a reason for the waiver"
	// WaiveFee @xyz: guard="-Amount <= float(max(0, days_between(Rental.RentalDate, Rental.ReturnDate ?? now()) - Rental.Inventory.Film.RentalDuration)) * sum(Rental.Inventory.Store.Policies, .LateFeePerDay) + sum(Rental.FeeAdjustments, .Amount) + 0.01", refuse="409:that is more than the late fee standing on rental {RentalID}"
	WaiveFee(StoreID, CustomerID, Q, InventoryID, RentalID) CounterCustomerPage
}

// The store manager (Section 6.4): KPI tiles, due back today, overdue, holds to pull, shelf health and staff.

// StorePage @ui: route="/dvd/store/{store_id}?hold_id={hold_id}", title="Store"
// StorePage @xyz: guard="StoreID in StoreIDs", refuse="404:no store {StoreID}"
// StorePage @xyz: value="Q = Blank"
// StorePage @xyz: value="PageNum = 1"
// StorePage @xyz: value="Manager = StaffName(first(filter(table(Store), .StoreID == StoreID)).ManagerStaffID)"
// StorePage @xyz: value="Stores = map(sort_by(table(Store), .StoreID), ({StoreID: .StoreID, HoldID: 0, Current: .StoreID == StoreID}))"
// StorePage @xyz: value="Here = filter(RentalFacts, .StoreID == StoreID)"
// StorePage @xyz: value="Waiting = filter(table(Hold), .StoreID == StoreID and .Status == 'waiting')"
// StorePage @xyz: value="Returned = filter(Here, !.Open)"
// StorePage @xyz: value="Kpis = [{Key: 'copies', Label: 'Copies', Value: format('%d', count(CopyFacts, .StoreID == StoreID and !.Retired))}, {Key: 'on_shelf', Label: 'On the shelf', Value: format('%d', count(StockFacts, .StoreID == StoreID))}, {Key: 'out', Label: 'Out', Value: format('%d', count(OpenRentals, .StoreID == StoreID))}, {Key: 'overdue', Label: 'Overdue', Value: format('%d', count(Overdue, .StoreID == StoreID))}, {Key: 'lost', Label: 'Lost risk', Value: format('%d', count(LostRentals, .StoreID == StoreID))}, {Key: 'holds', Label: 'Holds waiting', Value: format('%d', len(Waiting))}, {Key: 'revenue_7', Label: 'Revenue, 7 days', Value: Money(sum(map(filter(RevenueFacts, .StoreID == StoreID and .RentalDate > add_days(StoreNow, -7)), .Amount)))}, {Key: 'revenue_30', Label: 'Revenue, 30 days', Value: Money(sum(map(filter(RevenueFacts, .StoreID == StoreID and .RentalDate > add_days(StoreNow, -30)), .Amount)))}, {Key: 'late_rate', Label: 'Late returns', Value: Pct(count(Returned, .ReturnDays > .Duration), len(Returned))}]"
// StorePage @xyz: value="Phone(c int) = join_text(map(filter(CustomerSearch, .CustomerID == c), .Phone), Blank)"
// StorePage @xyz: value="DueToday = map(filter(OpenRentals, .StoreID == StoreID and format_date(.DueDate) == format_date(StoreNow)), ({RentalID: .RentalID, StoreID: StoreID, CustomerID: .CustomerID, Q: Blank, InventoryID: 0, Title: FilmTitle(.FilmID), Name: CustomerName(.CustomerID), Phone: Phone(.CustomerID), Due: format_date(.DueDate), DaysLate: 0, Lost: false}))"
// StorePage @xyz: value="Late = map(take(sort_by(filter(Overdue, .StoreID == StoreID), .DueDate), 25), ({RentalID: .RentalID, StoreID: StoreID, CustomerID: .CustomerID, Q: Blank, InventoryID: 0, Title: FilmTitle(.FilmID), Name: CustomerName(.CustomerID), Phone: Phone(.CustomerID), Due: format_date(.DueDate), DaysLate: days_between(.DueDate, StoreNow), Lost: days_between(.DueDate, StoreNow) > .Duration + LostAfter(.StoreID)}))"
// StorePage @xyz: value="ToPull = map(filter(Waiting, len(FilmInStock(.FilmID, StoreID)) > 0), ({HoldID: .HoldID, StoreID: StoreID, FilmID: .FilmID, Title: FilmTitle(.FilmID), Name: CustomerName(.CustomerID), Placed: format_date(.PlacedAt), Copies: len(FilmInStock(.FilmID, StoreID))}))"
// StorePage @xyz: value="RecentCopyIDs = distinct(map(filter(Here, .RentalDate > add_days(StoreNow, -90)), .InventoryID))"
// StorePage @xyz: value="IdleCopies = filter(CopyFacts, .StoreID == StoreID and !.Retired and !(.InventoryID in RecentCopyIDs))"
// StorePage @xyz: value="Retire = map(take(IdleCopies, 20), ({InventoryID: .InventoryID, Title: FilmTitle(.FilmID)}))"
// StorePage @xyz: value="Buy = map(distinct(map(filter(Waiting, len(FilmInStock(.FilmID, StoreID)) == 0), .FilmID)), (let f = #; ({FilmID: f, Title: FilmTitle(f), Copies: count(CopyFacts, .FilmID == f and .StoreID == StoreID and !.Retired), Holds: count(Waiting, .FilmID == f)})))"
// StorePage @xyz: value="Staff = map(StaffList, (let s = .StaffID; ({Name: .Name, StoreID: .StoreID, Rentals: count(RentalFacts, .StaffID == s and .RentalDate > add_days(StoreNow, -30)), Payments: Money(sum(map(filter(Payments, .StaffID == s and .PaymentDate > add_days(StoreNow, -30)), .Amount)))})))"
type StorePage interface {
	// Counter @ui: label="Counter", icon="upc-scan"
	Counter(StoreID, Q, PageNum) CounterPage
	// Serve @ui: label="Collect at the counter", placement="row"
	Serve(StoreID, CustomerID, Q, InventoryID, RentalID) CounterCustomerPage
	// Switch @ui: label="Switch store", placement="row"
	Switch(StoreID, HoldID) StorePage
	// Admin @ui: label="Admin", icon="gear"
	Admin() AdminPage

	// FulfilHold @ui: label="Pull for pickup", icon="bag-check", action="fulfil", entity="hold"
	// FulfilHold @xyz: guard="Status == 'waiting'", refuse="409:hold {HoldID} is {Status}, not waiting"
	// FulfilHold @xyz: guard="any(Film.Inventories, .StoreID == StoreID and !.Retired and !any(.Rentals, .ReturnDate == nil))", refuse="409:no copy of {Film.Title} is on the shelf at store {StoreID}"
	// FulfilHold @xyz: set="Status = 'ready'; LastUpdate = now()"
	FulfilHold(StoreID, HoldID) StorePage
}

// Merchandising (Section 6.5): the whole chain's catalogue. FilmID focuses one film: its depth per store and
// its copies, each with Transfer and Retire, and an Add copy per store. The state's StoreID and InventoryID
// are the store and copy the last move acted on.

// CatalogPage @ui: route="/dvd/catalog?film_id={film_id}&store_id={store_id}&inventory_id={inventory_id}", title="Catalogue"
// CatalogPage @xyz: value="HoldID = 0"
// CatalogPage @xyz: value="Facts = [{Key: 'titles', Label: 'Titles', Value: format('%d', len(Films))}, {Key: 'stocked', Label: 'Stocked titles', Value: format('%d', len(StockedIDs))}, {Key: 'never_stocked', Label: 'Never stocked', Value: format('%d', len(NeverStocked))}, {Key: 'never_rented', Label: 'Stocked, never rented', Value: format('%d', len(NeverRented))}, {Key: 'copies', Label: 'Copies in circulation', Value: format('%d', len(ActiveCopies))}, {Key: 'retired', Label: 'Retired copies', Value: format('%d', len(CopyFacts) - len(ActiveCopies))}, {Key: 'per_copy', Label: 'Rentals per copy', Value: format('%.2f', float(len(Rentals)) / float(max(1, len(ActiveCopies))))}, {Key: 'pareto', Label: 'Revenue from the top 20% of titles', Value: format('%.1f%%', Top20Share)}]"
// CatalogPage @xyz: value="Top = take(Utilisation, 20)"
// CatalogPage @xyz: value="Bottom = drop(Utilisation, len(Utilisation) - 20)"
// CatalogPage @xyz: value="ByRating = group(RevFilm, .R.Rating, .L.Amount)"
// CatalogPage @xyz: value="RentByRating = group(RentFilm, .R.Rating, 1.0)"
// CatalogPage @xyz: value="ByBand = group(RevFilm, Band(.R.Length), .L.Amount)"
// CatalogPage @xyz: value="ByYear = group(RevFilm, .R.ReleaseYear, .L.Amount)"
// CatalogPage @xyz: value="ByLanguage = group(RevFilm, .R.LanguageID, .L.Amount)"
// CatalogPage @xyz: value="ByFeature = map(FeatureNames, (let ft = #; sum(map(filter(RevFilm, contains(.R.SpecialFeatures, ft)), .L.Amount))))"
// CatalogPage @xyz: value="Charts = [bar_chart('Rentals per copy: top 20', map(Top, .Title), map(Top, .PerCopy), 560), bar_chart('Rentals per copy: bottom 20', map(Bottom, .Title), map(Bottom, .PerCopy), 560), line_chart(format('Pareto: the top 20%% of titles earn %.1f%% of revenue (cumulative share by title rank)', Top20Share), [series('cumulative revenue share %', ParetoPoints)], 560, 260), bar_chart('Revenue by rating', map(ByRating, .Key), map(ByRating, .Sum), 560), bar_chart('Rentals by rating', map(RentByRating, .Key), map(RentByRating, float(.Obs)), 560), bar_chart('Revenue by length', map(ByBand, .Key), map(ByBand, .Sum), 560), bar_chart('Revenue by special feature', FeatureNames, ByFeature, 560), bar_chart('Revenue by release year and language', concat(map(ByYear, format('%d', .Key)), map(ByLanguage, LanguageName(.Key))), concat(map(ByYear, .Sum), map(ByLanguage, .Sum)), 560)]"
// CatalogPage @xyz: value="UtilRows = map(Top, ({FilmID: .FilmID, StoreID: StoreID, InventoryID: 0, Title: .Title, Rentals: .Rentals, Copies: .Copies, PerCopy: format('%.2f', .PerCopy)}))"
// CatalogPage @xyz: value="Buy = map(take(sort_by(filter(Depth, .Copies > 0 and .Ratio > 0.8), .Ratio, true), 20), ({FilmID: .FilmID, StoreID: .StoreID, InventoryID: 0, Title: FilmTitle(.FilmID), Copies: .Copies, Concurrent: .Concurrent, Ratio: .Ratio}))"
// CatalogPage @xyz: value="Thin = filter(Depth, .Copies > 0 and .Ratio < 0.1)"
// CatalogPage @xyz: value="Rebalance = map(take(sort_by(Thin, .Ratio), 20), ({FilmID: .FilmID, StoreID: .StoreID, InventoryID: 0, Title: FilmTitle(.FilmID), Copies: .Copies, Concurrent: .Concurrent, Ratio: .Ratio}))"
// CatalogPage @xyz: value="Unstocked = map(NeverStocked, ({FilmID: .FilmID, StoreID: StoreID, InventoryID: 0, Title: .Title}))"
// CatalogPage @xyz: value="Focus = map(filter(FilmList, .FilmID == FilmID), ({Title: .Title, Category: .Category, Rating: .Rating, Rentals: RentCountOf(FilmID), Revenue: Money(sum(map(filter(RevenueByFilm, .Key == FilmID), .Sum)))}))"
// CatalogPage @xyz: value="FocusDepth = filter(Depth, .FilmID == FilmID)"
// CatalogPage @xyz: value="FocusCopies = map(sort_by(filter(CopyFacts, .FilmID == FilmID), .InventoryID), (let h = .StoreID; ({FilmID: FilmID, InventoryID: .InventoryID, Home: h, StoreID: first(filter(StoreIDs, # != h)), Retired: .Retired, Out: !.Retired and !(.InventoryID in StockIDs)})))"
// CatalogPage @xyz: value="AddRows = map(StoreIDs, ({FilmID: FilmID, StoreID: #, InventoryID: 0}))"
type CatalogPage interface {
	// Focus @ui: label="Open", placement="row"
	Focus(FilmID, StoreID, InventoryID) CatalogPage
	// Store @ui: label="Store manager", icon="shop"
	Store(StoreID, HoldID) StorePage
	// Admin @ui: label="Admin", icon="gear"
	Admin() AdminPage

	// AddCopy @ui: label="Add a copy", icon="plus-lg", action="add_copy", entity="inventory"
	// AddCopy @xyz: create="Inventory(FilmID = Input.FilmID, StoreID = Input.StoreID, Retired = false, LastUpdate = now())"
	// AddCopy @xyz: guard="exists(Film)", refuse="404:no film {FilmID}"
	// AddCopy @xyz: guard="exists(Store)", refuse="404:no store {StoreID}"
	AddCopy(FilmID, StoreID, InventoryID) CatalogPage
	// TransferCopy moves a copy on the shelf to the store in the payload.
	// TransferCopy @ui: label="Transfer", icon="arrow-left-right", action="transfer", entity="inventory"
	// TransferCopy @xyz: guard="!Retired", refuse="409:copy {InventoryID} is retired"
	// TransferCopy @xyz: guard="!any(Rentals, .ReturnDate == nil)", refuse="409:copy {InventoryID} of {Film.Title} is out: transfer it when it is back"
	// TransferCopy @xyz: guard="Input.StoreID != StoreID", refuse="409:copy {InventoryID} is already at store {StoreID}"
	// TransferCopy @xyz: set="StoreID = Input.StoreID; LastUpdate = now()"
	TransferCopy(FilmID, StoreID, InventoryID) CatalogPage
	// RetireCopy @ui: label="Retire", icon="archive", action="retire", entity="inventory", confirm="Retire this copy? It leaves the shelf for good."
	// RetireCopy @xyz: guard="!Retired", refuse="409:copy {InventoryID} is already retired"
	// RetireCopy @xyz: guard="!any(Rentals, .ReturnDate == nil)", refuse="409:copy {InventoryID} of {Film.Title} is out: retire it when it is back"
	// RetireCopy @xyz: set="Retired = true; LastUpdate = now()"
	RetireCopy(FilmID, StoreID, InventoryID) CatalogPage
}

// The executive page (Section 6.8): a KPI strip per store over the last 30 days of the store clock, and three
// charts over the whole history. A single column on a phone, a full-bleed grid on a TV.

// ExecPage @ui: route="/dvd/exec", title="Exec"
// ExecPage @xyz: value="From = Blank"
// ExecPage @xyz: value="To = Blank"
// ExecPage @xyz: value="Since = add_days(StoreNow, -30)"
// ExecPage @xyz: value="Before = add_days(StoreNow, -60)"
// ExecPage @xyz: value="Strip(s int) = let now30 = sum(map(filter(RevenueFacts, .StoreID == s and .RentalDate > Since), .Amount)); let prev30 = sum(map(filter(RevenueFacts, .StoreID == s and .RentalDate > Before and .RentalDate <= Since), .Amount)); let open = count(OpenRentals, .StoreID == s); let copies = count(ActiveCopies, .StoreID == s); [{Key: 'revenue_30', Label: 'Revenue, 30 days', Value: Money(now30)}, {Key: 'change', Label: 'Change on the 30 days before', Value: prev30 > 0.0 ? format('%.1f%%', (now30 / prev30 - 1.0) * 100.0) : '-'}, {Key: 'active', Label: 'Customers renting, 30 days', Value: format('%d', len(distinct(map(filter(RentalFacts, .StoreID == s and .RentalDate > Since), .CustomerID))))}, {Key: 'per_day', Label: 'Rentals per day, 30 days', Value: format('%.1f', float(count(RentalFacts, .StoreID == s and .RentalDate > Since)) / 30.0)}, {Key: 'utilisation', Label: 'Rentals per copy', Value: format('%.2f', float(count(RentalFacts, .StoreID == s)) / float(max(1, copies)))}, {Key: 'overdue', Label: 'Overdue of out', Value: Pct(count(Overdue, .StoreID == s), open)}, {Key: 'receivables', Label: 'Unpaid rent', Value: Money(sum(map(filter(Unpaid, .StoreID == s), .Rate)))}]"
// ExecPage @xyz: value="Stores = map(StoreIDs, (let s = #; ({StoreID: s, Manager: StaffName(first(filter(table(Store), .StoreID == s)).ManagerStaffID), Kpis: Strip(s)})))"
// ExecPage @xyz: value="Trend(s int) = series(format('store %d', s), map(group(filter(RevenueFacts, .StoreID == s), YM(.RentalDate), .Amount), point(MonthLabel(.Key), .Sum)))"
// ExecPage @xyz: value="Charts = [line_chart('Revenue by month and store', map(StoreIDs, Trend(#)), 560, 260), bar_chart('Category mix (revenue)', map(SalesByFilmCategory, .Category), map(SalesByFilmCategory, .Total), 560), bar_chart('Store comparison (revenue)', map(SalesByStore, format('Store %d (%s)', .StoreID, .Manager)), map(SalesByStore, .Total), 560)]"
type ExecPage interface {
	// Insights @ui: label="Insights", icon="graph-up", args=",,0"
	Insights(From, To, StoreID) InsightsPage
	// Home @ui: label="Home", icon="house"
	Home() HomePage
	// Admin @ui: label="Admin", icon="gear"
	Admin() AdminPage
}

// Analytics (Section 6.6): every panel is a value returning chart records, drawn by ui/shared/dvd/gohtml.charts.xyz.
// From, To and StoreID filter the rentals and their revenue (revenue counts on the day of the rental); empty
// From and To are the whole history, store 0 is every store.

// InsightsPage @ui: route="/dvd/insights?from={from}&to={to}&store_id={store_id}", title="Insights"
// InsightsPage @xyz: guard="trim(From) == Blank or len(trim(From)) == 10", refuse="400:from is a date like 2026-04-01"
// InsightsPage @xyz: guard="trim(To) == Blank or len(trim(To)) == 10", refuse="400:to is a date like 2026-06-30"
// InsightsPage @xyz: guard="StoreID == 0 or StoreID in StoreIDs", refuse="404:no store {StoreID}"
// InsightsPage @xyz: value="Segment = Blank"
// InsightsPage @xyz: value="Q = Blank"
// InsightsPage @xyz: value="PageNum = 1"
// InsightsPage @xyz: value="FromT = trim(From) == Blank ? FirstRental : date(trim(From))"
// InsightsPage @xyz: value="ToT = trim(To) == Blank ? StoreNow : date(trim(To))"
// InsightsPage @xyz: value="InR(t time, s int) = t >= FromT and t < add_days(ToT, 1) and (StoreID == 0 or s == StoreID)"
// InsightsPage @xyz: value="R = filter(RentalFacts, InR(.RentalDate, .StoreID))"
// InsightsPage @xyz: value="Rev = filter(RevenueFacts, InR(.RentalDate, .StoreID))"
// InsightsPage @xyz: value="RevTotal = sum(map(Rev, .Amount))"
// InsightsPage @xyz: value="RangeText = format_date(FromT) + ' to ' + format_date(ToT) + (StoreID == 0 ? ', all stores' : format(', store %d', StoreID))"
// InsightsPage @xyz: value="Done = filter(R, !.Open)"
// InsightsPage @xyz: value="Kpis = [{Key: 'revenue', Label: 'Revenue', Value: Money(RevTotal)}, {Key: 'rentals', Label: 'Rentals', Value: format('%d', len(R))}, {Key: 'customers', Label: 'Customers renting', Value: format('%d', len(distinct(map(R, .CustomerID))))}, {Key: 'per_rental', Label: 'Revenue per rental', Value: Money(RevTotal / float(max(1, len(R))))}, {Key: 'late', Label: 'Late returns', Value: Pct(count(Done, .ReturnDays > .Duration), len(Done))}, {Key: 'unpaid', Label: 'Unpaid rentals (all time)', Value: format('%d', len(Unpaid))}, {Key: 'receivable', Label: 'Unpaid rent (all time)', Value: Money(sum(map(Unpaid, .Rate)))}, {Key: 'rate_rentals', Label: 'Pearson: rental rate vs rentals', Value: format('%.2f', RateRentals)}]"
// InsightsPage @xyz: value="Ranges = concat([{From: Blank, To: Blank, StoreID: StoreID, Label: 'All history', Current: trim(From) == Blank and trim(To) == Blank}], map(AllMonths, (let t = MonthStart(int(# / 100), # % 100); ({From: format_date(t), To: format_date(LastDay(t)), StoreID: StoreID, Label: MonthLabel(#), Current: trim(From) == format_date(t)}))))"
// InsightsPage @xyz: value="StoreChips = map(concat([0], StoreIDs), ({From: From, To: To, StoreID: #, Label: # == 0 ? 'All stores' : format('Store %d', #), Current: # == StoreID}))"
// InsightsPage @xyz: value="Daily = group(Rev, format_date(.RentalDate), .Amount)"
// InsightsPage @xyz: value="Roll7 = map(Daily, (let t = date(.Key); point(.Key, round(sum(map(filter(Daily, date(.Key) > add_days(t, -7) and date(.Key) <= t), .Sum)) / 7.0 * 100.0) / 100.0)))"
// InsightsPage @xyz: value="CumStore(s int) = let d = group(filter(Rev, .StoreID == s), format_date(.RentalDate), .Amount); let c = cumsum(map(d, .Sum)); series(format('store %d', s), map(range(len(d)), point(d[#].Key, round(c[#]))))"
// InsightsPage @xyz: value="Monthly = group(Rev, YM(.RentalDate), .Amount)"
// InsightsPage @xyz: value="Growth = map(range(len(Monthly)), # == 0 ? 0.0 : round((Monthly[#].Sum / Monthly[# - 1].Sum - 1.0) * 1000.0) / 10.0)"
// InsightsPage @xyz: value="TimeCharts = [line_chart('Cumulative revenue by store', map(StoreIDs, CumStore(#)), 560, 260), line_chart('Daily revenue and its 7-day mean', [series('daily', map(Daily, point(.Key, .Sum))), series('7-day mean', Roll7)], 560, 260), bar_chart('Revenue by month', map(Monthly, MonthLabel(.Key)), map(Monthly, .Sum), 560), bar_chart('Growth on the previous month with rentals (%)', map(Monthly, MonthLabel(.Key)), Growth, 560)]"
// InsightsPage @xyz: value="CatTotals = sort_by(group(Rev, .CategoryID, .Amount), .Sum, true)"
// InsightsPage @xyz: value="CatRows = map(CatTotals, ({Category: CategoryName(.Key), Total: Money(.Sum)}))"
// InsightsPage @xyz: value="Months = map(Monthly, .Key)"
// InsightsPage @xyz: value="CatYM = group(Rev, .CategoryID * 1000000 + YM(.RentalDate), .Amount)"
// InsightsPage @xyz: value="CatMap = heatmap_bands('Revenue by category and month', 'dollars by the month of the rental; rows sorted by the last month', 'last month', '$', 'categories', map(Categories, (let k = .CategoryID; band_row(.Name, 'categories', map(Months, (let m = #; sum(map(filter(CatYM, .Key == k * 1000000 + m), .Sum))))))), map(Months, MonthLabel(#)))"
// InsightsPage @xyz: value="StoreRows = map(StoreIDs, (let s = #; let rv = filter(Rev, .StoreID == s); let rr = filter(R, .StoreID == s); ({StoreID: s, Manager: StaffName(first(filter(table(Store), .StoreID == s)).ManagerStaffID), Revenue: Money(sum(map(rv, .Amount))), Rentals: len(rr), Customers: len(distinct(map(rr, .CustomerID))), PerRental: Money(sum(map(rv, .Amount)) / float(max(1, len(rr))))})))"
// InsightsPage @xyz: value="StoreMonthly(s int) = series(format('store %d', s), map(group(filter(Rev, .StoreID == s), YM(.RentalDate), .Amount), point(MonthLabel(.Key), .Sum)))"
// InsightsPage @xyz: value="CatCharts = [bar_chart('Revenue by category (sales_by_film_category)', map(CatTotals, CategoryName(.Key)), map(CatTotals, .Sum), 560), line_chart('Stores by month (sales_by_store)', map(StoreIDs, StoreMonthly(#)), 560, 260)]"
// InsightsPage @xyz: value="FilmRev = sort_by(group(Rev, .FilmID, .Amount), .Sum, true)"
// InsightsPage @xyz: value="TopFilmsRev = take(FilmRev, 10)"
// InsightsPage @xyz: value="ActorRev = take(sort_by(group(join(FilmRev, table(FilmActor), .Key, .FilmID), .R.ActorID, .L.Sum), .Sum, true), 10)"
// InsightsPage @xyz: value="CustRev = group(Rev, .CustomerID, .Amount)"
// InsightsPage @xyz: value="TopCust = take(sort_by(CustRev, .Sum, true), 10)"
// InsightsPage @xyz: value="GeoRev = join(CustRev, CustomerList, .Key, .CustomerID)"
// InsightsPage @xyz: value="TopCountries = take(sort_by(group(GeoRev, .R.Country, .L.Sum), .Sum, true), 10)"
// InsightsPage @xyz: value="TopCities = take(sort_by(group(GeoRev, .R.City, .L.Sum), .Sum, true), 10)"
// InsightsPage @xyz: value="TopCharts = [bar_chart('Top films', map(TopFilmsRev, FilmTitle(.Key)), map(TopFilmsRev, .Sum), 560), bar_chart('Top actors (revenue of their films)', map(ActorRev, ActorName(.Key)), map(ActorRev, .Sum), 560), bar_chart('Top customers', map(TopCust, CustomerName(.Key)), map(TopCust, .Sum), 560), bar_chart('Top countries', map(TopCountries, .Key), map(TopCountries, .Sum), 560), bar_chart('Top cities', map(TopCities, .Key), map(TopCities, .Sum), 560)]"
// InsightsPage @xyz: value="WH = group(R, weekday(.RentalDate) * 100 + hour(.RentalDate), 1.0)"
// InsightsPage @xyz: value="WeekMap = heatmap_bands('Rentals by weekday and hour', 'rental counts by the hour of the store clock', '23h', 'rentals', 'days', map(range(1, 8, 1), (let d = #; band_row(DayNames[d - 1], format('%d %s', d, DayNames[d - 1]), map(range(24), (let h = #; sum(map(filter(WH, .Key == d * 100 + h), float(.Obs)))))))), map(range(24), format('%02d', #)))"
// InsightsPage @xyz: value="Hist = group(Done, .ReturnDays, 1.0)"
// InsightsPage @xyz: value="DoneFilms = join(Done, Films, .FilmID, .FilmID)"
// InsightsPage @xyz: value="KeptByRating = group(DoneFilms, .R.Rating, float(.L.ReturnDays))"
// InsightsPage @xyz: value="AllowedByRating = group(DoneFilms, .R.Rating, float(.L.Duration))"
// InsightsPage @xyz: value="LateByCat = group(Done, .CategoryID, .ReturnDays > .Duration ? 1.0 : 0.0)"
// InsightsPage @xyz: value="OwedLate = sum(map(R, float(max(0, .ReturnDays - .Duration)) * LateFee(.StoreID)))"
// InsightsPage @xyz: value="DurCharts = [bar_chart('Days kept (returned rentals)', map(Hist, format('%d days', .Key)), map(Hist, float(.Obs)), 560), bar_chart('Days kept and days allowed, by rating (mean)', concat(map(KeptByRating, .Key + ' kept'), map(AllowedByRating, .Key + ' allowed')), concat(map(KeptByRating, .Sum / float(.Obs)), map(AllowedByRating, .Sum / float(.Obs))), 560), bar_chart('Late returns by category (%)', map(LateByCat, CategoryName(.Key)), map(LateByCat, .Sum * 100.0 / float(.Obs)), 560), bar_chart('Fees owed and paid ($)', ['rent owed', 'late fees owed', 'paid'], [sum(map(R, .Rate)), OwedLate, RevTotal], 560)]"
// InsightsPage @xyz: value="RecvCharts = [bar_chart('Unpaid rentals by age (all time)', map(Ageing, .Label), map(Ageing, float(.N)), 560), bar_chart('Unpaid rent by age ($, all time)', map(Ageing, .Label), map(Ageing, .Amount), 560)]"
// InsightsPage @xyz: value="Debtors = map(take(sort_by(BalanceRows, .Balance, true), 10), ({StoreID: CustStore(.CustomerID), CustomerID: .CustomerID, Q: Blank, InventoryID: 0, RentalID: 0, Name: CustomerName(.CustomerID), Owes: Money(.Balance)}))"
// InsightsPage @xyz: value="SegRows = map(SegmentNames, (let s = #; let xs = filter(RFM, .Segment == s); ({Segment: s, Q: Blank, PageNum: 1, Size: len(xs), Revenue: Money(sum(map(xs, .Monetary)))})))"
// InsightsPage @xyz: value="SegCharts = [bar_chart('Customers by RFM segment (all time)', SegmentNames, map(SegRows, float(.Size)), 560), bar_chart('Lifetime revenue by RFM segment ($)', SegmentNames, map(SegmentNames, (let s = #; sum(map(filter(RFM, .Segment == s), .Monetary)))), 560), line_chart('Monthly churn: renters of the month before who did not rent (%)', [series('churn', map(Churn, point(MonthLabel(.Month), round(.Rate * 10.0) / 10.0)))], 560, 260)]"
// InsightsPage @xyz: value="CohortRows = map(Cohorts, ({Month: .Month, Size: .Size, Month0: format('%.0f%%', first(.Values))}))"
// InsightsPage @xyz: value="TopFilmID = first(MostRented).FilmID"
// InsightsPage @xyz: value="Also = AlsoCounts(TopFilmID)"
// InsightsPage @xyz: value="AlsoCharts = [bar_chart('Customers who rented ' + FilmTitle(TopFilmID) + ' also rented', map(Also, FilmTitle(.Key)), map(Also, float(.Obs)), 560)]"
// InsightsPage @xyz: value="Maps = [CatMap, WeekMap, CohortMap, CorrMap]"
type InsightsPage interface {
	// Range @ui: label="Range", placement="row"
	Range(From, To, StoreID) InsightsPage
	// Collect @ui: label="Collect", placement="row"
	Collect(StoreID, CustomerID, Q, InventoryID, RentalID) CounterCustomerPage
	// Seg @ui: label="Customers in this segment", placement="row"
	Seg(Segment, Q, PageNum) MarketingPage
	// Admin @ui: label="Admin", icon="gear"
	Admin() AdminPage
}

// Customers & marketing (Section 6.7): the customer_list view with segment, lifetime value, last rental and
// balance, name search and paging; the rewards report and the win-back candidates.

// MarketingPage @ui: route="/dvd/customers?segment={segment}&q={q}&page_num={page_num}", title="Customers"
// MarketingPage @xyz: value="From = Blank"
// MarketingPage @xyz: value="To = Blank"
// MarketingPage @xyz: value="StoreID = 1"
// MarketingPage @xyz: value="PageNo = max(PageNum, 1)"
// MarketingPage @xyz: value="List = filter(CustomerSearch, (Segment == Blank or SegOf(.CustomerID) == Segment) and (trim(Q) == Blank or contains(.Text, lower(trim(Q)))))"
// MarketingPage @xyz: value="Total = len(List)"
// MarketingPage @xyz: value="Pages = PageCount(Total, 25)"
// MarketingPage @xyz: value="Shown = map(take(drop(List, (PageNo - 1) * 25), 25), (let c = .CustomerID; let rs = RentalsByCust[c]; ({CustomerID: c, Name: .Name, Email: .Email, Country: CountryOf(c), Home: .StoreID, Active: .Active, Segment: SegOf(c), Value: Money(Paid(c)), Last: len(rs) > 0 ? format_date(max(map(rs, .RentalDate))) : '-', Owes: Money(Balance(c))})))"
// MarketingPage @xyz: value="PrevLink = {Segment: Segment, Q: Q, PageNum: max(PageNo - 1, 1)}"
// MarketingPage @xyz: value="NextLink = {Segment: Segment, Q: Q, PageNum: min(PageNo + 1, Pages)}"
// MarketingPage @xyz: value="Chips = concat([{Segment: Blank, Q: Q, PageNum: 1, Label: 'Everyone', Size: len(CustomerSearch), Current: Segment == Blank}], map(SegmentNames, (let s = #; ({Segment: s, Q: Q, PageNum: 1, Label: s, Size: count(RFM, .Segment == s), Current: Segment == s}))))"
// MarketingPage @xyz: value="RewardsRows = map(RewardsReport(7, 20.0), ({CustomerID: .Key, Name: CustomerName(.Key), Payments: .Obs, Spend: Money(.Sum)}))"
// MarketingPage @xyz: value="RewardsLabel = MonthLabel(RewardsMonth)"
// MarketingPage @xyz: value="MedianValue = quantile(map(RFM, .Monetary), 0.5)"
// MarketingPage @xyz: value="WinBack = map(take(sort_by(filter(RFM, (.Segment == 'At risk' or .Segment == 'Hibernating') and .Monetary > MedianValue), .Monetary, true), 25), ({CustomerID: .CustomerID, Name: CustomerName(.CustomerID), Segment: .Segment, Value: Money(.Monetary), Days: int(.Recency)}))"
type MarketingPage interface {
	// Seg @ui: label="Segment", placement="row"
	Seg(Segment, Q, PageNum) MarketingPage
	// Prev @ui: label="Previous", icon="chevron-left"
	Prev(Segment, Q, PageNum) MarketingPage
	// Next @ui: label="Next", icon="chevron-right"
	Next(Segment, Q, PageNum) MarketingPage
	// Open @ui: label="Open", placement="row"
	Open(CustomerID) CustomerPage
	// Insights @ui: label="Insights", icon="graph-up", args=",,0"
	Insights(From, To, StoreID) InsightsPage
	// Register @ui: label="Register a customer", icon="person-plus"
	Register(StoreID) RegisterPage
	// Admin @ui: label="Admin", icon="gear"
	Admin() AdminPage
}

// CustomerPage @ui: route="/dvd/customer/{customer_id}", title="Customer"
// CustomerPage @xyz: guard="CustomerID in CustomerIDs", refuse="404:no customer {CustomerID}"
// CustomerPage @xyz: value="Segment = Blank"
// CustomerPage @xyz: value="Q = Blank"
// CustomerPage @xyz: value="PageNum = 1"
// CustomerPage @xyz: value="Row = CustRow(CustomerID)"
// CustomerPage @xyz: value="Who = first(filter(CustomerList, .CustomerID == CustomerID))"
// CustomerPage @xyz: value="Created = format_date(Row.CreateDate)"
// CustomerPage @xyz: value="Place = let a = first(filter(table(Address), .AddressID == Row.AddressID)); a.Address + ', ' + trim(a.District) + ' ' + trim(a.PostalCode)"
// CustomerPage @xyz: value="Seg = SegOf(CustomerID)"
// CustomerPage @xyz: value="Scores = map(filter(RFM, .CustomerID == CustomerID), ({R: .R, F: .F, M: .M}))"
// CustomerPage @xyz: value="Owes = Money(Balance(CustomerID))"
// CustomerPage @xyz: value="Spend = Money(Paid(CustomerID))"
// CustomerPage @xyz: value="Mine = MyRentals(CustomerID)"
// CustomerPage @xyz: value="LateFees = Money(sum(map(Mine, LateOf(.RentalID))))"
// CustomerPage @xyz: value="AdjustedText = Money(Adjusted(CustomerID))"
// CustomerPage @xyz: value="Timeline = map(take(sort_by(concat(map(Mine, ({When: .RentalDate, Kind: 'rental', Text: FilmTitle(.FilmID) + (.Open ? ' (out)' : Blank)})), map(filter(Payments, .CustomerID == CustomerID), ({When: .PaymentDate, Kind: 'payment', Text: Money(.Amount)}))), .When, true), 40), ({When: format_date(.When), Kind: .Kind, Text: .Text}))"
// CustomerPage @xyz: value="Genres = map(take(sort_by(group(Mine, .CategoryID, 1.0), .Obs, true), 3), ({Name: CategoryName(.Key), N: .Obs}))"
// CustomerPage @xyz: value="Stars = map(take(sort_by(group(filter(table(FilmActor), .FilmID in MyFilms(CustomerID)), .ActorID, 1.0), .Obs, true), 3), ({Name: ActorName(.Key), N: .Obs}))"
// CustomerPage @xyz: value="Watching = map(filter(table(Watchlist), .CustomerID == CustomerID and .Active), ({Title: FilmTitle(.FilmID), Added: format_date(.AddedAt)}))"
// CustomerPage @xyz: value="Holding = map(filter(table(Hold), .CustomerID == CustomerID), ({Title: FilmTitle(.FilmID), Status: .Status, StoreID: .StoreID}))"
// CustomerPage @xyz: value="AtCounter = map(StoreIDs, ({StoreID: #, CustomerID: CustomerID, Q: Blank, InventoryID: 0, RentalID: 0, Home: # == Row.StoreID}))"
type CustomerPage interface {
	// Customers @ui: label="Customers", icon="people"
	Customers(Segment, Q, PageNum) MarketingPage
	// Counter @ui: label="At the counter", placement="row"
	Counter(StoreID, CustomerID, Q, InventoryID, RentalID) CounterCustomerPage

	// Deactivate @ui: label="Deactivate", icon="person-dash", action="deactivate", entity="customer", confirm="Deactivate this customer?"
	// Deactivate @xyz: guard="Active", refuse="409:{FirstName} {LastName} is already inactive"
	// Deactivate @xyz: guard="!any(Rentals, .ReturnDate == nil)", refuse="409:{FirstName} {LastName} still has rentals out"
	// Deactivate @xyz: set="Activebool = false; Active = false; LastUpdate = now()"
	Deactivate(CustomerID) CustomerPage
	// Reactivate @ui: label="Reactivate", icon="person-check", action="reactivate", entity="customer"
	// Reactivate @xyz: guard="!Active", refuse="409:{FirstName} {LastName} is already active"
	// Reactivate @xyz: set="Activebool = true; Active = true; LastUpdate = now()"
	Reactivate(CustomerID) CustomerPage
}

// RegisterCustomer (Section 6.7) is a two-step wizard, as grow's setup: step 1 creates the Address and lists
// the addresses without a customer yet; each continues to step 2, which creates the Customer at it.

// RegisterPage @ui: route="/dvd/register?store_id={store_id}", title="Register a customer"
// RegisterPage @xyz: guard="StoreID in StoreIDs", refuse="404:no store {StoreID}"
// RegisterPage @xyz: value="Segment = Blank"
// RegisterPage @xyz: value="Q = Blank"
// RegisterPage @xyz: value="PageNum = 1"
// RegisterPage @xyz: value="Cities = sort_by(map(join(table(City), table(Country), .CountryID, .CountryID), ({CityID: .L.CityID, Label: .L.City + ', ' + .R.Country})), .Label)"
// RegisterPage @xyz: value="Used = concat(map(Customers, .AddressID), map(table(Staff), .AddressID), map(table(Store), .AddressID))"
// RegisterPage @xyz: value="Fresh = map(take(filter(sort_by(table(Address), .AddressID, true), !(.AddressID in Used)), 10), ({StoreID: StoreID, AddressID: .AddressID, Line: .Address, Phone: .Phone, City: CityName(.CityID)}))"
type RegisterPage interface {
	// Continue @ui: label="Continue", placement="row"
	Continue(StoreID, AddressID) RegisterCustomerPage
	// Customers @ui: label="Customers", icon="people"
	Customers(Segment, Q, PageNum) MarketingPage

	// CreateAddress @ui: label="Save the address", icon="house-add", action="register_address", entity="address"
	// CreateAddress @xyz: create="Address(Address = Input.Address, District = Input.District, CityID = Input.CityID, PostalCode = Input.PostalCode, Phone = Input.Phone, LastUpdate = now())"
	// CreateAddress @xyz: guard="trim(Address) != ''", refuse="400:enter the street address"
	// CreateAddress @xyz: guard="exists(City)", refuse="400:pick a city"
	// CreateAddress @xyz: guard="trim(Phone) != ''", refuse="400:enter a phone number"
	CreateAddress(StoreID) RegisterPage
}

// RegisterCustomerPage @ui: route="/dvd/register/{store_id}/address/{address_id}", title="Register a customer"
// RegisterCustomerPage @xyz: guard="StoreID in StoreIDs", refuse="404:no store {StoreID}"
// RegisterCustomerPage @xyz: guard="AddressID in map(table(Address), .AddressID)", refuse="404:no address {AddressID}"
// RegisterCustomerPage @xyz: value="Addr = map(filter(table(Address), .AddressID == AddressID), ({Line: .Address, Phone: .Phone, City: CityName(.CityID)}))"
// RegisterCustomerPage @xyz: value="Registered = map(filter(Customers, .AddressID == AddressID), ({CustomerID: .CustomerID, Name: .FirstName + ' ' + .LastName}))"
type RegisterCustomerPage interface {
	// Open @ui: label="Open the customer", placement="row"
	Open(CustomerID) CustomerPage
	// Back @ui: label="Back", icon="arrow-left"
	Back(StoreID) RegisterPage

	// CreateCustomer @ui: label="Register", icon="person-plus", action="register", entity="customer"
	// CreateCustomer @xyz: create="Customer(StoreID = Input.StoreID, FirstName = Input.FirstName, LastName = Input.LastName, Email = Input.Email, AddressID = Input.AddressID, Activebool = true, Active = true, CreateDate = now(), LastUpdate = now())"
	// CreateCustomer @xyz: guard="trim(FirstName) != '' and trim(LastName) != ''", refuse="400:enter a first and a last name"
	// CreateCustomer @xyz: guard="Email contains '@'", refuse="400:enter an email address"
	// CreateCustomer @xyz: guard="exists(Store)", refuse="404:no store {StoreID}"
	// CreateCustomer @xyz: guard="exists(Address)", refuse="404:no address {AddressID}"
	// CreateCustomer @xyz: guard="len(Address.Customers) == 0", refuse="409:a customer is already registered at address {AddressID}"
	CreateCustomer(StoreID, AddressID) RegisterCustomerPage
}

// The catalog: the types' own list pages.

// ActorsPage @ui: route="/actor", title="Actor"
type ActorsPage interface {
	Actors() []Actor
}

// AddressesPage @ui: route="/address", title="Address"
type AddressesPage interface {
	Addresses() []Address
}

// CategoriesPage @ui: route="/category", title="Category"
type CategoriesPage interface {
	Categories() []Category
}

// CitiesPage @ui: route="/city", title="City"
type CitiesPage interface {
	Cities() []City
}

// CountriesPage @ui: route="/country", title="Country"
type CountriesPage interface {
	Countries() []Country
}

// CustomersPage @ui: route="/customer", title="Customer"
type CustomersPage interface {
	Customers() []Customer
}

// FilmsPage @ui: route="/film", title="Film"
type FilmsPage interface {
	Films() []Film
}

// InventoriesPage @ui: route="/inventory", title="Inventory"
type InventoriesPage interface {
	Inventories() []Inventory
}

// LanguagesPage @ui: route="/language", title="Language"
type LanguagesPage interface {
	Languages() []Language
}

// PaymentsPage @ui: route="/payment", title="Payment"
type PaymentsPage interface {
	Payments() []Payment
}

// RentalsPage @ui: route="/rental", title="Rental"
type RentalsPage interface {
	Rentals() []Rental
}

// StaffPage @ui: route="/staff", title="Staff"
type StaffPage interface {
	Staff() []Staff
}

// StoresPage @ui: route="/store", title="Store"
type StoresPage interface {
	Stores() []Store
}

// WatchlistsPage @ui: route="/watchlist", title="Watchlist"
type WatchlistsPage interface {
	Watchlists() []Watchlist
}

// FilmReviewsPage @ui: route="/film_review", title="Film Review"
type FilmReviewsPage interface {
	FilmReviews() []FilmReview
}

// HoldsPage @ui: route="/hold", title="Hold"
type HoldsPage interface {
	Holds() []Hold
}

// FeeAdjustmentsPage @ui: route="/fee_adjustment", title="Fee Adjustment"
type FeeAdjustmentsPage interface {
	FeeAdjustments() []FeeAdjustment
}

// StorePoliciesPage @ui: route="/store_policy", title="Store Policy"
type StorePoliciesPage interface {
	StorePolicies() []StorePolicy
}
