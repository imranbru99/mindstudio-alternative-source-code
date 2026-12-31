package app

import (
	"fmt"
	"maps"
	"slices"

	"github.com/imranbru99/mindstudio-alternative-source-code/internal/flow"
	"github.com/imranbru99/mindstudio-alternative-source-code/internal/platform"
)

// starter is a finished app that a company changes to fit. Prices, rates and rules in it are invented.
type starter struct {
	Key, Purpose string
	Def          flow.Def
	Tables       map[string][2]string // short name to title and rows
	Papers       map[string][2]string // short name to title and text
	Examples     []flow.Example
}

type (
	screen = flow.Screen
	item   = flow.Item
	field  = flow.Out
	answer = flow.Answers
	list   = []string
)

func opts(kv ...string) []flow.Option {
	out := []flow.Option{}
	for i := 0; i+1 < len(kv); i += 2 {
		out = append(out, flow.Option{Key: kv[i], Label: kv[i+1]})
	}
	return out
}

const readBy = "Our team reads these answers to handle this request, and for nothing else."

func rules(see string, days int) flow.Rules {
	r := flow.Rules{Door: "link", See: see, Days: days, Mail: true, Visitor: 20, Daily: 500, Contact: "office@example.com"}
	if see != "nobody" {
		r.Consent = readBy
	}
	return r
}

func costs(r flow.Rules) flow.Rules { r.CallCents, r.MonthCents = 2, 2000; return r }

// starters are shown when somebody makes a new app. Each brings examples, and all of them pass.
var starters = []starter{
	{
		Key: "expenses", Purpose: "Works out travel expenses, so that nobody has to look up daily rates.",
		Def: flow.Def{Name: "Travel expenses", Intro: "Enter your trip and your receipts. You get the sum and a claim that you can hand in.", Color: "lemon", Lang: "en", Rules: rules("nobody", 30), Screens: []screen{
			{ID: "trip", Kind: "ask", Title: "Your trip", Items: []item{
				{Key: "traveller", Kind: "text", Label: "Your name", Must: true},
				{Key: "country", Kind: "choice", Label: "Where did you go?", Must: true, Options: opts("home", "Within the country", "near", "To a neighbouring country", "far", "Further away")},
				{Key: "first", Kind: "date", Label: "First day", Must: true},
				{Key: "last", Kind: "date", Label: "Last day", Must: true}}},
			{ID: "costs", Kind: "ask", Title: "What you paid", Items: []item{
				{Key: "own_car", Kind: "yes", Label: "Did you use your own car?", Must: true},
				{Key: "breakfasts", Kind: "number", Label: "How many breakfasts were included in the hotel?", Help: "Each one lowers the daily rate by 5.60.", Must: true, Min: "0", Max: "60"},
				{Key: "receipts", Kind: "number", Label: "Receipts for hotel and tickets, all together", Unit: "EUR", Decimals: 2, Min: "0", Max: "20000"}}},
			{ID: "car", Kind: "ask", Title: "Your car", When: "own_car", Items: []item{{Key: "km", Kind: "number", Label: "Kilometres there and back", Unit: "km", Must: true, Min: "1", Max: "5000"}}},
			{ID: "sums", Kind: "work", Title: "Sums", When: "last >= first", Items: []item{
				{Key: "trip_days", Kind: "calc", Label: "Days", Formula: "days(first, last) + 1"},
				{Key: "rate", Kind: "lookup", Label: "Rate per day", Table: "daily_rates", Column: "destination", Match: "equal", Formula: "country", Take: "rate"},
				{Key: "allowance", Kind: "calc", Label: "Daily allowance", Formula: "max(trip_days * rate - breakfasts * 5.60, 0)"},
				{Key: "mileage", Kind: "calc", Label: "Mileage", Formula: "round(either(km, 0) * 0.30, 2)"},
				{Key: "total", Kind: "calc", Label: "Total", Formula: "allowance + mileage + either(receipts, 0)"}}},
			{ID: "wrong", Kind: "result", Title: "Please check the dates", When: "last < first", Text: "The last day, {last}, is before the first day, {first}. Go back and change one of them."},
			{ID: "claim", Kind: "result", Title: "Your claim", Items: []item{
				{Key: "sum", Kind: "total", Label: "You get back", Formula: "total", Decimals: 2, Unit: "EUR"},
				{Key: "how", Kind: "part", Label: "How it adds up", Text: "- {trip_days} days at {rate:2} EUR, less {breakfasts} breakfasts: {allowance:2} EUR\n- Own car: {mileage:2} EUR\n- Receipts: {receipts:2} EUR"},
				{Key: "text", Kind: "part", Label: "To hand in", Text: "{traveller} travelled from {first} to {last} and claims **{total:2} EUR**."},
				{Key: "keep", Kind: "part", When: "either(receipts, 0) > 0", Text: "Keep the receipts. Accounting needs the originals."}}},
		}},
		Tables: map[string][2]string{"daily_rates": {"Daily rates for travel", "Destination,Rate\nhome,28\nnear,45\nfar,62\n"}},
		Examples: []flow.Example{
			{Name: "Three days with the car", Day: "2026-05-11", Answers: answer{"traveller": {"Ada Moss"}, "country": {"home"}, "first": {"2026-05-04"}, "last": {"2026-05-06"}, "own_car": {"yes"}, "breakfasts": {"2"}, "km": {"412"}, "receipts": {"219.90"}}, Expect: list{"trip_days = 3", "allowance = 72.80", "mileage = 123.60", "total = 416.30"}},
			{Name: "Dates the wrong way round", Day: "2026-05-11", Answers: answer{"traveller": {"Ben Aldous"}, "country": {"far"}, "first": {"2026-05-09"}, "last": {"2026-05-06"}, "own_car": {"no"}, "breakfasts": {"0"}}, Expect: list{"empty(total)"}},
		},
	},
	{
		Key: "quote", Purpose: "Gives people a price for a move before they call.",
		Def: flow.Def{Name: "What will my move cost?", Intro: "Six questions, about two minutes. You see a price at the end, and nobody calls you.", Color: "apricot", Lang: "en", Langs: list{"de", "ar"}, Rules: rules("nobody", 60), Screens: []screen{
			{ID: "home", Kind: "ask", Title: "Your home", Items: []item{
				{Key: "size", Kind: "choice", Label: "How large is it?", Must: true, Options: opts("one", "One room", "two", "Two rooms", "three", "Three rooms", "four", "Four rooms or more")},
				{Key: "floor", Kind: "number", Label: "On which floor?", Help: "0 is the ground floor.", Must: true, Min: "0", Max: "30"}}},
			{ID: "stairs", Kind: "ask", Title: "Up and down", When: "floor > 0", Items: []item{{Key: "lift", Kind: "yes", Label: "Is there a lift that takes furniture?", Must: true}}},
			{ID: "way", Kind: "ask", Title: "The day and the way", Items: []item{
				{Key: "km", Kind: "number", Label: "How far is it to the new home?", Unit: "km", Must: true, Min: "1", Max: "900"},
				{Key: "day", Kind: "date", Label: "When do you want to move?", Must: true},
				{Key: "extras", Kind: "many", Label: "What else can we do?", Options: opts("boxes", "Pack the boxes", "piano", "Carry a piano", "store", "Store things for a month")}}},
			{ID: "price", Kind: "work", Title: "Price", Items: []item{
				{Key: "crew", Kind: "lookup", Label: "People", Table: "moving_rates", Column: "size", Match: "equal", Formula: "size", Take: "people"},
				{Key: "hours", Kind: "lookup", Label: "Hours", Table: "moving_rates", Column: "size", Match: "equal", Formula: "size", Take: "hours"},
				{Key: "climb", Kind: "calc", Label: "Extra for stairs", Formula: "if(floor > 0 and not either(lift, no), floor * 35, 0)"},
				{Key: "added", Kind: "calc", Label: "Extras", Formula: `if(has(extras, "boxes"), 180, 0) + if(has(extras, "piano"), 240, 0) + if(has(extras, "store"), 95, 0)`},
				{Key: "work", Kind: "calc", Label: "Work and way", Formula: "crew * hours * 42 + km * 1.80"},
				{Key: "weekend", Kind: "calc", Label: "Weekend extra", Formula: "if(weekday(day) >= 6, round(work * 0.25, 2), 0)"},
				{Key: "price_from", Kind: "calc", Label: "Lowest price", Formula: "down(work + climb + added + weekend, 10)"},
				{Key: "price_to", Kind: "calc", Label: "Highest price", Formula: "up(price_from * 1.15, 10)"}}},
			{ID: "late", Kind: "result", Title: "That day is too soon", When: "days(today(), day) < 3", Text: "We need three days to plan. {day} is too close. Go back and choose a later day, or call us."},
			{ID: "offer", Kind: "result", Title: "Your move on {day}", Items: []item{
				{Key: "range", Kind: "total", Label: "Between {price_from:0} EUR and", Formula: "price_to", Unit: "EUR"},
				{Key: "why", Kind: "part", Label: "What is in it", Text: "- {crew} people for {hours} hours, and a van for {km} km: {work:2} EUR\n- Stairs: {climb:2} EUR\n- Extras: {added:2} EUR\n- Weekend: {weekend:2} EUR"},
				{Key: "note", Kind: "part", Text: "This is an estimate and not a contract. The upper end leaves room for things that nobody can see in a form."}}},
		}, Words: map[string]map[string]string{
			"de": {"name": "Was kostet mein Umzug?", "intro": "Sechs Fragen, etwa zwei Minuten. Am Ende sehen Sie einen Preis, und niemand ruft Sie an.", "contact": "office@example.com",
				"home.title": "Ihre Wohnung", "size.label": "Wie groß ist sie?", "size=one": "Ein Zimmer", "size=two": "Zwei Zimmer", "size=three": "Drei Zimmer", "size=four": "Vier Zimmer oder mehr", "floor.label": "In welchem Stock?", "floor.help": "0 ist das Erdgeschoss.",
				"stairs.title": "Hinauf und hinunter", "lift.label": "Gibt es einen Aufzug, in den Möbel passen?", "way.title": "Tag und Weg", "km.label": "Wie weit ist es zur neuen Wohnung?", "km.unit": "km", "day.label": "Wann möchten Sie umziehen?", "extras.label": "Was können wir noch tun?", "extras=boxes": "Kisten packen", "extras=piano": "Ein Klavier tragen", "extras=store": "Einen Monat einlagern",
				"late.title": "Der Tag ist zu nah", "late.text": "Wir brauchen drei Tage zum Planen. Der {day} ist zu nah. Gehen Sie zurück und wählen Sie einen späteren Tag, oder rufen Sie an.",
				"offer.title": "Ihr Umzug am {day}", "range.label": "Zwischen {price_from:0} EUR und", "range.unit": "EUR", "why.label": "Was darin steckt", "why.text": "- {crew} Personen für {hours} Stunden und ein Transporter für {km} km: {work:2} EUR\n- Treppen: {climb:2} EUR\n- Weitere Leistungen: {added:2} EUR\n- Wochenende: {weekend:2} EUR", "note.text": "Das ist eine Schätzung und kein Vertrag. Das obere Ende lässt Platz für Dinge, die man in einem Formular nicht sieht."},
			"ar": {"name": "كم تكلفة انتقالي؟", "intro": "ستة أسئلة، نحو دقيقتين. سترى السعر في النهاية، ولن يتصل بك أحد.", "contact": "office@example.com",
				"home.title": "منزلك", "size.label": "ما حجمه؟", "size=one": "غرفة واحدة", "size=two": "غرفتان", "size=three": "ثلاث غرف", "size=four": "أربع غرف أو أكثر", "floor.label": "في أي طابق؟", "floor.help": "الرقم 0 هو الطابق الأرضي.",
				"stairs.title": "الصعود والنزول", "lift.label": "هل يوجد مصعد يتسع للأثاث؟", "way.title": "اليوم والطريق", "km.label": "كم يبعد المنزل الجديد؟", "km.unit": "كم", "day.label": "متى تريد الانتقال؟", "extras.label": "ماذا يمكننا أن نفعل أيضًا؟", "extras=boxes": "تعبئة الصناديق", "extras=piano": "حمل بيانو", "extras=store": "تخزين الأغراض شهرًا",
				"late.title": "هذا اليوم قريب جدًا", "late.text": "نحتاج إلى ثلاثة أيام للتخطيط. {day} قريب جدًا. ارجع واختر يومًا لاحقًا، أو اتصل بنا.",
				"offer.title": "انتقالك في {day}", "range.label": "بين {price_from:0} يورو و", "range.unit": "يورو", "why.label": "ما يشمله السعر", "why.text": "- {crew} أشخاص لمدة {hours} ساعات وشاحنة لمسافة {km} كم: {work:2} يورو\n- الدرج: {climb:2} يورو\n- خدمات إضافية: {added:2} يورو\n- عطلة نهاية الأسبوع: {weekend:2} يورو", "note.text": "هذا تقدير وليس عقدًا. يترك الحد الأعلى مجالًا لأشياء لا تظهر في نموذج."},
		}},
		Tables: map[string][2]string{"moving_rates": {"People and hours per move", "Size,People,Hours\none,2,3\ntwo,2,5\nthree,3,6\nfour,4,8\n"}},
		Examples: []flow.Example{
			{Name: "Third floor without a lift, on a Saturday", Day: "2026-05-04", Answers: answer{"size": {"two"}, "floor": {"3"}, "lift": {"no"}, "km": {"18"}, "day": {"2026-05-30"}, "extras": {"boxes"}}, Expect: list{"climb = 105", "added = 180", "weekend = 113.10", "price_from = 850", "price_to = 980"}},
			{Name: "Ground floor on a Tuesday", Day: "2026-05-04", Answers: answer{"size": {"four"}, "floor": {"0"}, "km": {"120"}, "day": {"2026-05-26"}}, Expect: list{"climb = 0", "weekend = 0", "price_from = 1560"}},
			{Name: "Tomorrow is too soon", Day: "2026-05-04", Answers: answer{"size": {"one"}, "floor": {"1"}, "lift": {"yes"}, "km": {"5"}, "day": {"2026-05-05"}}, Expect: list{"days(today(), day) = 1"}},
		},
	},
	{
		Key: "leave", Purpose: "Tells colleagues how many days a holiday takes, with public holidays.",
		Def: flow.Def{Name: "Leave check", Intro: "See how many days of leave your holiday takes before you ask for it.", Color: "mint", Lang: "en", Rules: rules("nobody", 14), Screens: []screen{
			{ID: "when", Kind: "ask", Title: "Your holiday", Items: []item{
				{Key: "first", Kind: "date", Label: "First day away", Must: true},
				{Key: "last", Kind: "date", Label: "Last day away", Must: true},
				{Key: "left", Kind: "number", Label: "How many days of leave do you have left?", Must: true, Min: "0", Max: "60", Decimals: 1}}},
			{ID: "sums", Kind: "work", Title: "Days", When: "last >= first", Items: []item{
				{Key: "free", Kind: "rows", Label: "Public holidays on working days", Table: "public_holidays", Formula: "row.date >= first and row.date <= last and weekday(row.date) <= 5", Show: list{"date", "name"}, Limit: 20},
				{Key: "needed", Kind: "calc", Label: "Days of leave", Formula: "workdays(first, last) - count(free)"},
				{Key: "rest", Kind: "calc", Label: "Days left afterwards", Formula: "left - needed"},
				{Key: "ask_by", Kind: "calc", Label: "Ask until", Formula: "adddays(first, if(needed > 5, -42, -14))"}}},
			{ID: "wrong", Kind: "result", Title: "Please check the dates", When: "last < first", Text: "The last day is before the first day."},
			{ID: "short", Kind: "result", Title: "Not enough days left", When: "rest < 0", Text: "This takes **{needed} days**, and you have {left}. Make it shorter, or talk to your manager about unpaid days."},
			{ID: "fits", Kind: "result", Title: "That works", Items: []item{
				{Key: "take", Kind: "total", Label: "Days of leave", Formula: "needed", Decimals: 0},
				{Key: "then", Kind: "part", Text: "You have {rest} days left afterwards. Please ask for it until **{ask_by}**."},
				{Key: "late", Kind: "part", When: "ask_by < today()", Text: "That date has passed. Talk to your manager directly."},
				{Key: "bank", Kind: "table", Label: "Days that cost you nothing", Table: "free"}}},
		}},
		Tables: map[string][2]string{"public_holidays": {"Public holidays", "Date,Name\n2026-01-01,New Year\n2026-04-03,Good Friday\n2026-04-06,Easter Monday\n2026-05-01,First of May\n2026-12-25,Christmas Day\n2026-12-26,Second day of Christmas\n2027-01-01,New Year\n2027-03-26,Good Friday\n2027-03-29,Easter Monday\n2027-05-01,First of May\n2027-12-25,Christmas Day\n2027-12-26,Second day of Christmas\n"}},
		Examples: []flow.Example{
			{Name: "Two weeks around Easter", Day: "2026-01-12", Answers: answer{"first": {"2026-03-30"}, "last": {"2026-04-10"}, "left": {"24"}}, Expect: list{"count(free) = 2", "needed = 8", "rest = 16", "ask_by = adddays(first, -42)"}},
			{Name: "Too few days left", Day: "2026-01-12", Answers: answer{"first": {"2026-07-06"}, "last": {"2026-07-17"}, "left": {"4.5"}}, Expect: list{"needed = 10", "rest = -5.5"}},
		},
	},
	{
		Key: "complaint", Purpose: "Drafts a calm reply to a complaint, with a remedy from our own list.",
		Def: flow.Def{Name: "Reply to a complaint", Intro: "Paste what a customer wrote. You get a draft with the remedy that our list allows. Read it before you send it.", Color: "rose", Lang: "en", Rules: costs(rules("nobody", 7)), Screens: []screen{
			{ID: "in", Kind: "ask", Title: "The complaint", Items: []item{
				{Key: "customer", Kind: "text", Label: "Name of the customer", Must: true},
				{Key: "words", Kind: "long", Label: "What did they write?", Must: true, Max: "4000"},
				{Key: "worth", Kind: "number", Label: "Value of the order", Unit: "EUR", Must: true, Decimals: 2, Min: "0", Max: "50000"}}},
			{ID: "steps", Kind: "work", Title: "Draft", Items: []item{
				{Key: "read", Kind: "model", Label: "Read the complaint", Text: "Read what a customer wrote. Say what it is about, sum it up in one neutral sentence, and write two or three calm sentences that show we understood. Promise nothing: the remedy is added later.", Send: list{"words"}, Without: "words", Fields: []field{
					{Key: "about", Label: "What it is about", Kind: "choice", Options: opts("late", "late, delay, delivery, waiting, arrive, days", "damaged", "damaged, broken, scratch, dent, crack, defect", "billing", "invoice, charged, bill, paid, twice, price", "other", "anything else")},
					{Key: "summary", Label: "Summary in one sentence", Kind: "text", Plain: "Please read the message above and sum it up here.", Max: 300},
					{Key: "calm", Label: "Two or three calm sentences", Kind: "text", Plain: "Thank you for writing to us. I am sorry that this did not go as it should. I have read your message and looked into it.", Max: 900}}},
				{Key: "remedy", Kind: "lookup", Label: "Remedy", Table: "remedies", Column: "about", Match: "equal", Formula: "read.about", Take: "promise"},
				{Key: "share", Kind: "lookup", Label: "Part of the value", Table: "remedies", Column: "about", Match: "equal", Formula: "read.about", Take: "percent"},
				{Key: "credit", Kind: "calc", Label: "Credit", Formula: "round(worth * share / 100, 2)"},
				{Key: "letter", Kind: "compose", Label: "Letter", Text: "Dear {customer},\n\n{read.calm}\n\n{remedy}"}}},
			{ID: "draft", Kind: "result", Title: "Draft for {customer}", Items: []item{
				{Key: "body", Kind: "part", Text: "{letter}"},
				{Key: "why", Kind: "part", Label: "For you", Text: "- Sorted under: {read.about}\n- In short: {read.summary}"},
				{Key: "money", Kind: "total", When: "credit > 0", Label: "Credit you may offer", Formula: "credit", Decimals: 2, Unit: "EUR"},
				{Key: "boss", Kind: "part", When: "worth > 1000", Text: "The order is worth more than 1,000 EUR. Show the draft to your manager first."}}},
		}},
		Tables: map[string][2]string{"remedies": {"Remedies for complaints", "About,Percent,Promise\nlate,10,We take 10 percent off the order because it came late.\ndamaged,25,\"Please send us a photo. We repair or replace the piece, or take 25 percent off if you keep it.\"\nbilling,0,Our accounting checks the invoice and writes to you within three working days.\nother,0,A colleague will call you within two working days.\n"}},
		Examples: []flow.Example{
			{Name: "A dent in the wardrobe", Day: "2026-05-04", Answers: answer{"customer": {"Noor Hale"}, "words": {"The wardrobe has a dent and the door is broken."}, "worth": {"640"}}, Expect: list{`read.about = "damaged"`, "credit = 160", `contains(letter, "Noor Hale")`}},
			{Name: "Charged twice", Day: "2026-05-04", Answers: answer{"customer": {"Tom Reyes"}, "words": {"I was charged two times for one bill."}, "worth": {"89.90"}}, Given: map[string]map[string]string{"read": {"about": "billing", "summary": "The customer was charged twice.", "calm": "Thank you for telling us about the second charge."}}, Expect: list{`read.about = "billing"`, "credit = 0", `contains(remedy, "three working days")`}},
		},
	},
	{
		Key: "course", Purpose: "Helps people find the course that fits, in a short conversation.",
		Def: flow.Def{Name: "Which course fits me?", Intro: "Four short questions, then you see the courses that fit.", Mode: "chat", Color: "sky", Lang: "en", Rules: rules("nobody", 30), Screens: []screen{
			{ID: "talk", Kind: "ask", Items: []item{
				{Key: "topic", Kind: "choice", Label: "What would you like to learn?", Must: true, Options: opts("bread", "Baking bread", "wood", "Working with wood", "photo", "Taking photographs")},
				{Key: "level", Kind: "choice", Label: "How much do you know already?", Must: true, Options: opts("new", "I am new to it", "some", "I have done it before")},
				{Key: "evening", Kind: "yes", Label: "Are evenings the only time you have?", Must: true},
				{Key: "budget", Kind: "number", Label: "How much would you like to spend at most?", Unit: "EUR", Must: true, Min: "0", Max: "2000"}}},
			{ID: "look", Kind: "work", Title: "Courses", Items: []item{{Key: "fits", Kind: "rows", Label: "Courses that fit", Table: "courses", Formula: `row.topic = topic and row.level = level and row.price <= budget and (not evening or row.time = "evening")`, Show: list{"course", "begins", "time", "price"}, Limit: 5}}},
			{ID: "none", Kind: "result", Title: "Nothing fits at the moment", When: "count(fits) = 0", Text: "There is no course about “{topic}” with these answers. New courses come every quarter. A higher limit or another time may help."},
			{ID: "found", Kind: "result", Title: "These fit", Items: []item{{Key: "t", Kind: "table", Table: "fits"}, {Key: "next", Kind: "part", Text: "Write to us with the name of the course to get a place."}}},
		}},
		Tables: map[string][2]string{"courses": {"Courses of this quarter", "Course,Topic,Level,Begins,Time,Price\nFirst loaves,bread,new,2026-09-14,evening,120\nSourdough weekend,bread,some,2026-10-03,weekend,210\nRye and spelt,bread,some,2026-09-22,evening,145\nA stool in four evenings,wood,new,2026-09-08,evening,180\nJoints without screws,wood,some,2026-10-10,weekend,260\nSeeing light,photo,new,2026-09-17,evening,95\nPortraits,photo,some,2026-09-26,weekend,170\n"}},
		Examples: []flow.Example{
			{Name: "Bread in the evening", Day: "2026-08-20", Answers: answer{"topic": {"bread"}, "level": {"some"}, "evening": {"yes"}, "budget": {"150"}}, Expect: list{"count(fits) = 1"}},
			{Name: "Too little money for wood", Day: "2026-08-20", Answers: answer{"topic": {"wood"}, "level": {"some"}, "evening": {"no"}, "budget": {"100"}}, Expect: list{"count(fits) = 0"}},
		},
	},
	{
		Key: "returns", Purpose: "Answers whether something can come back, and what to pack.",
		Def: flow.Def{Name: "Can I send it back?", Intro: "Answer a few questions and get a checklist for your parcel.", Color: "lilac", Lang: "en", Rules: rules("nobody", 30), Screens: []screen{
			{ID: "thing", Kind: "ask", Title: "What you bought", Items: []item{
				{Key: "kind", Kind: "choice", Label: "What is it?", Must: true, Options: opts("clothes", "Clothes or shoes", "device", "A device with a plug or battery", "made", "Something made to measure")},
				{Key: "got", Kind: "date", Label: "When did you get it?", Must: true},
				{Key: "broken", Kind: "yes", Label: "Is it broken or not what you ordered?", Must: true}}},
			{ID: "state", Kind: "ask", Title: "How it looks now", When: "not broken", Items: []item{
				{Key: "used", Kind: "yes", Label: "Have you used it, apart from trying it?", Must: true},
				{Key: "price", Kind: "number", Label: "What did it cost?", Unit: "EUR", Must: true, Decimals: 2, Min: "0", Max: "20000"}}},
			{ID: "rule", Kind: "work", Title: "Rule", Items: []item{
				{Key: "until", Kind: "calc", Label: "Last day", Formula: "if(broken, addmonths(got, 24), adddays(got, 30))"},
				{Key: "back", Kind: "choose", Label: "Money back", Cases: []flow.Case{{When: "broken", Formula: "100"}, {When: `kind = "made"`, Formula: "0"}, {When: "either(used, no)", Formula: "60"}, {Formula: "100"}}},
				{Key: "money", Kind: "calc", Label: "Amount", Formula: "round(either(price, 0) * back / 100, 2)"}}},
			{ID: "late", Kind: "result", Title: "The time is over", When: "today() > until", Text: "The last day was {until}. Write to us if there is a special reason."},
			{ID: "no", Kind: "result", Title: "This one stays with you", When: "back = 0", Text: "Things made to measure cannot come back unless something is wrong with them."},
			{ID: "yes_page", Kind: "result", Title: "Yes, until {until}", Items: []item{
				{Key: "sum", Kind: "total", When: "not broken", Label: "You get back", Formula: "money", Decimals: 2, Unit: "EUR"},
				{Key: "pack", Kind: "part", Label: "Put into the parcel", Text: "- The item with everything that belongs to it\n- A copy of the invoice\n- A note with your name"},
				{Key: "photo", Kind: "part", When: "broken", Text: "Please take a photo of the fault before you pack it. We pay the postage."},
				{Key: "plug", Kind: "part", When: `kind = "device"`, Text: "Remove your accounts and your data from the device first. Tape over the contacts of loose batteries."}}},
		}},
		Examples: []flow.Example{
			{Name: "Shoes, worn once outside", Day: "2026-05-20", Answers: answer{"kind": {"clothes"}, "got": {"2026-05-02"}, "broken": {"no"}, "used": {"yes"}, "price": {"89.90"}}, Expect: list{"back = 60", "money = 53.94"}},
			{Name: "A broken lamp after a year", Day: "2027-05-20", Answers: answer{"kind": {"device"}, "got": {"2026-02-28"}, "broken": {"yes"}}, Expect: list{"back = 100", "today() <= until"}},
			{Name: "A made-to-measure shelf", Day: "2026-05-20", Answers: answer{"kind": {"made"}, "got": {"2026-05-02"}, "broken": {"no"}, "used": {"no"}, "price": {"900"}}, Expect: list{"back = 0"}},
		},
	},
	{
		Key: "jobad", Purpose: "Turns notes about a job into an ad and points out words that put people off.",
		Def: flow.Def{Name: "Job ad helper", Intro: "Write down what the job is about. You get a draft and a list of things to check.", Color: "mint", Lang: "en", Rules: costs(rules("nobody", 30)), Screens: []screen{
			{ID: "job", Kind: "ask", Title: "The job", Items: []item{
				{Key: "title", Kind: "text", Label: "Title of the job", Must: true, Max: "100"},
				{Key: "tasks", Kind: "long", Label: "What will the person do?", Help: "Notes are enough.", Must: true, Max: "2000"},
				{Key: "place", Kind: "text", Label: "Where?", Must: true}}},
			{ID: "terms", Kind: "ask", Title: "The terms", Items: []item{
				{Key: "hours", Kind: "number", Label: "Hours per week", Must: true, Min: "1", Max: "48", Decimals: 1},
				{Key: "pay_from", Kind: "number", Label: "Pay per hour, lowest", Unit: "EUR", Must: true, Decimals: 2, Min: "1", Max: "500"},
				{Key: "pay_to", Kind: "number", Label: "Pay per hour, highest", Unit: "EUR", Must: true, Decimals: 2, Min: "1", Max: "500"}}},
			{ID: "write", Kind: "work", Title: "Draft", Items: []item{
				{Key: "month_from", Kind: "calc", Label: "Lowest per month", Formula: "round(hours * pay_from * 52 / 12, 0)"},
				{Key: "month_to", Kind: "calc", Label: "Highest per month", Formula: "round(hours * pay_to * 52 / 12, 0)"},
				{Key: "young", Kind: "calc", Label: "Words about age", Formula: `contains(tasks, "young") or contains(tasks, "digital native") or contains(title, "junior")`},
				{Key: "ad", Kind: "model", Label: "Write the ad", Text: "Write the middle part of a job ad from the notes: one friendly opening sentence and a short paragraph about the work. Use only what the notes say. No pay, no hours, no promises.", Send: list{"title", "tasks", "place"}, Without: "words", Fields: []field{{Key: "body", Label: "Middle part", Kind: "text", Plain: "We are looking for a new colleague in {place}. This is what you will do:\n\n{tasks}", Max: 1500}}}}},
			{ID: "wrong", Kind: "result", Title: "Please check the pay", When: "pay_to < pay_from", Text: "The highest pay is below the lowest."},
			{ID: "ready", Kind: "result", Title: "{title}", Items: []item{
				{Key: "text", Kind: "part", Text: "{ad.body}"},
				{Key: "money", Kind: "part", Text: "**{hours} hours a week, {pay_from:2} to {pay_to:2} EUR per hour.** That is {month_from:0} to {month_to:0} EUR a month."},
				{Key: "age", Kind: "part", When: "young", Label: "Please check", Text: "Your notes contain words about age. They can put people off, and in many places the law does not allow them."},
				{Key: "wide", Kind: "part", When: "pay_to > pay_from * 1.4", Label: "Please check the range", Text: "The highest pay is more than 40 percent above the lowest. Applicants will ask what it depends on."}}},
		}},
		Examples: []flow.Example{
			{Name: "Driver with a clear range", Day: "2026-05-04", Answers: answer{"title": {"Driver"}, "tasks": {"Drive the van, load and unload with one colleague."}, "place": {"Leeds"}, "hours": {"38.5"}, "pay_from": {"15.50"}, "pay_to": {"18"}}, Expect: list{"month_from = 2586", "month_to = 3003", "not young", `contains(ad.body, "Leeds")`}},
			{Name: "Notes with words about age", Day: "2026-05-04", Answers: answer{"title": {"Office help"}, "tasks": {"Phone and mail in a young team."}, "place": {"York"}, "hours": {"20"}, "pay_from": {"14"}, "pay_to": {"21"}}, Expect: list{"young", "pay_to > pay_from * 1.4"}},
		},
	},
	{
		Key: "rules", Purpose: "Answers questions about our house rules and shows where the answer stands.",
		Def: flow.Def{Name: "Ask the house rules", Intro: "Ask a question in your own words. You always see the passage that the answer comes from.", Mode: "chat", Color: "lemon", Lang: "en", Rules: costs(rules("nobody", 7)), Screens: []screen{
			{ID: "q", Kind: "ask", Items: []item{{Key: "question", Kind: "long", Label: "What would you like to know?", Must: true, Max: "500"}}},
			{ID: "search", Kind: "work", Title: "Search", Items: []item{
				{Key: "places", Kind: "find", Label: "Passages", Text: "{question}", Papers: list{"house_rules"}, Limit: 3},
				{Key: "say", Kind: "model", Label: "Answer from the passages", When: "count(places) > 0", Text: "Answer the question from the passages only.", Send: list{"question", "places"}, Without: "words", Fields: []field{{Key: "answer", Label: "Answer", Kind: "cited", Plain: "The rules do not say anything about this."}}}}},
			{ID: "none", Kind: "result", Title: "The rules do not say", When: "count(places) = 0", Text: "There is no passage about this. Ask the office, and tell them that the rules should mention it."},
			{ID: "found", Kind: "result", Title: "This is what the rules say", Items: []item{
				{Key: "a", Kind: "part", Text: "{say.answer}"},
				{Key: "where", Kind: "table", Label: "Where it stands", Table: "places"}}},
		}},
		Papers: map[string][2]string{"house_rules": {"House rules", "# Opening hours\nThe building is open from Monday to Friday, seven to nineteen. Outside of these hours you need a key from the office.\n\n# Visitors\nGuests sign in at the front desk and wear a badge. A guest is never left alone in the workshop.\n\n# Dogs\nDogs may come to the office on Fridays if nobody in the room objects. In the kitchen and the workshop they are not allowed.\n\n# Bicycles\nBicycles stand in the yard. Charging a battery inside of the building is only allowed in the metal cabinet next to the gate.\n\n# Kitchen\nWhoever uses the last of the coffee orders more. Food in the fridge without a name is thrown away on Friday at noon.\n\n# Lost keys\nTell the office on the same day when a key is lost. The first replacement is free, each further one costs 25 EUR.\n"}},
		Examples: []flow.Example{
			{Name: "Bringing a dog", Day: "2026-05-04", Answers: answer{"question": {"Can I bring my dog on Friday?"}}, Expect: list{"count(places) >= 1", `contains(say.answer, "Dogs may come")`}},
			{Name: "One dog, in other words", Day: "2026-05-04", Answers: answer{"question": {"May I bring my dog?"}}, Expect: list{`contains(say.answer, "Dogs may come")`}},
			{Name: "Something the rules do not know", Day: "2026-05-04", Answers: answer{"question": {"Who repairs the elevator?"}}, Expect: list{"count(places) = 0"}},
		},
	},
	{
		Key: "ithelp", Purpose: "Sorts IT problems, gives first steps and tells people how fast help comes.",
		Def: flow.Def{Name: "IT help", Intro: "Describe the problem. You get first steps at once, and the team sees your report.", Color: "sky", Lang: "en", Rules: rules("editor", 90), Screens: []screen{
			{ID: "what", Kind: "ask", Title: "The problem", Items: []item{
				{Key: "person", Kind: "text", Label: "Your name", Must: true},
				{Key: "area", Kind: "choice", Label: "What is it about?", Must: true, Options: opts("login", "I cannot sign in", "print", "Printing", "network", "Internet or network", "other", "Something else")},
				{Key: "many_people", Kind: "yes", Label: "Are other people affected too?", Must: true},
				{Key: "stopped", Kind: "yes", Label: "Does it stop you from working?", Must: true}}},
			{ID: "more", Kind: "ask", Title: "A few details", Items: []item{
				{Key: "details", Kind: "long", Label: "What did you see?", Help: "Never write a password here.", Must: true, Max: "2000"},
				{Key: "picture", Kind: "file", Label: "A picture of the screen"}}},
			{ID: "sort", Kind: "work", Title: "Sorting", Items: []item{
				{Key: "level", Kind: "choose", Label: "Priority", Cases: []flow.Case{{When: "many_people and stopped", Formula: `"high"`}, {When: "many_people or stopped", Formula: `"normal"`}, {Formula: `"low"`}}},
				{Key: "answer_in", Kind: "choose", Label: "Hours until an answer", Cases: []flow.Case{{When: `level = "high"`, Formula: "1"}, {When: `level = "normal"`, Formula: "8"}, {Formula: "24"}}},
				{Key: "steps", Kind: "lookup", Label: "First steps", Table: "first_steps", Column: "area", Match: "equal", Formula: "area", Take: "steps", Else: `"Restart the device and try again."`}}},
			{ID: "done", Kind: "result", Title: "Thank you, {person}", Items: []item{
				{Key: "soon", Kind: "total", Label: "Working hours until you hear from us, at most", Formula: "answer_in"},
				{Key: "try", Kind: "part", Label: "Try this meanwhile", Text: "{steps}"}}},
		}},
		Tables: map[string][2]string{"first_steps": {"First steps for IT problems", "Area,Steps\nlogin,\"Check whether caps lock is on. Then open the sign-in page in a private window.\"\nprint,\"Switch the printer off for ten seconds. Then send one page only.\"\nnetwork,\"Move closer to the access point, or use a cable. Check whether other pages open.\"\n"}},
		Examples: []flow.Example{
			{Name: "The network is down for everybody", Day: "2026-05-04", Answers: answer{"person": {"Lena"}, "area": {"network"}, "many_people": {"yes"}, "stopped": {"yes"}, "details": {"No page opens."}}, Expect: list{`level = "high"`, "answer_in = 1", `contains(steps, "cable")`}},
			{Name: "Something small", Day: "2026-05-04", Answers: answer{"person": {"Sam"}, "area": {"other"}, "many_people": {"no"}, "stopped": {"no"}, "details": {"The clock is wrong."}}, Expect: list{`level = "low"`, `contains(steps, "Restart")`}},
		},
	},
	{
		Key: "event", Purpose: "Takes registrations for an event and works out the price.",
		Def: flow.Def{Name: "Open day registration", Intro: "Sign up for our open day. It takes one minute.", Color: "rose", Lang: "en", Rules: rules("editor", 60), Screens: []screen{
			{ID: "who", Kind: "ask", Title: "About you", Items: []item{
				{Key: "guest", Kind: "text", Label: "Your name", Must: true},
				{Key: "address", Kind: "email", Label: "Your e-mail address", Must: true},
				{Key: "others", Kind: "number", Label: "How many people do you bring?", Must: true, Min: "0", Max: "6"}}},
			{ID: "plan", Kind: "ask", Title: "What you would like to do", Items: []item{
				{Key: "parts", Kind: "many", Label: "Choose what interests you", Must: true, Options: opts("tour", "Tour of the workshop (free)", "class", "Short class (12 EUR per person)", "lunch", "Lunch (9.50 EUR per person)")},
				{Key: "food", Kind: "long", Label: "Is there anything you cannot eat?", Max: "300"}}},
			{ID: "sums", Kind: "work", Title: "Sums", Items: []item{
				{Key: "people", Kind: "calc", Label: "People", Formula: "others + 1"},
				{Key: "cost", Kind: "calc", Label: "Price", Formula: `people * (if(has(parts, "class"), 12, 0) + if(has(parts, "lunch"), 9.50, 0))`}}},
			{ID: "done", Kind: "result", Title: "See you there, {guest}", Items: []item{
				{Key: "pay", Kind: "total", When: "cost > 0", Label: "To pay at the door for {people} people", Formula: "cost", Decimals: 2, Unit: "EUR"},
				{Key: "have", Kind: "part", Text: "You chose: {parts}. Doors open at ten."},
				{Key: "stay", Kind: "part", Text: "If you cannot come, open your private link and delete the registration. Then somebody else gets the place."}}},
		}},
		Examples: []flow.Example{
			{Name: "Three people with lunch and class", Day: "2026-05-04", Answers: answer{"guest": {"Ivy Marsh"}, "address": {"ivy@example.com"}, "others": {"2"}, "parts": {"class", "lunch"}}, Expect: list{"people = 3", "cost = 64.50"}},
			{Name: "One person for the tour", Day: "2026-05-04", Answers: answer{"guest": {"Joe Lund"}, "address": {"joe@example.com"}, "others": {"0"}, "parts": {"tour"}}, Expect: list{"cost = 0"}},
		},
	},
}

// plant makes a draft from a starter. Tables and papers that exist already under the same short name stay as they are.
func (s *service) plant(ws, user int64, key string) (int64, error) {
	if key == "" || key == "empty" {
		return s.add(ws, user, flow.Def{Name: "New app", Rules: flow.Rules{Days: 30, Visitor: 20, Daily: 500}, Screens: []screen{
			{ID: "s1", Kind: "ask", Title: "First page", Items: []item{{Key: "q1", Kind: "text", Label: "Your first question", Must: true}}},
			{ID: "s2", Kind: "result", Title: "Thank you", Text: "You wrote: {q1}"},
		}}, "")
	}
	i := slices.IndexFunc(starters, func(x starter) bool { return x.Key == key })
	if i < 0 {
		return 0, fail("Choose one of the starters.")
	}
	x := starters[i]
	w, err := s.a.DB.One("SELECT * FROM workspaces WHERE id=?", ws)
	if err != nil {
		return 0, err
	}
	for table, rows := range map[string]map[string][2]string{"tables": x.Tables, "papers": x.Papers} {
		for _, k := range slices.Sorted(maps.Keys(rows)) {
			if s.a.DB.Int("SELECT COUNT(*) FROM "+table+" WHERE workspace_id=? AND short=?", ws, k) > 0 {
				continue
			}
			if lim, ok := s.a.PlanOf(w).Limits[table]; ok && lim >= 0 && s.a.DB.Int("SELECT COUNT(*) FROM "+table+" WHERE workspace_id=?", ws) >= lim {
				return 0, fail("This starter brings its own %s, and your plan includes %d.", table, lim)
			}
			more := Row{"name": rows[k][0], "remark": "Came with the starter “" + x.Def.Name + "”. The values are invented."}
			more[map[string]string{"tables": "rows", "papers": "text"}[table]] = rows[k][1]
			if err := s.put(ws, user, table, k, more); err != nil {
				return 0, err
			}
		}
	}
	id, err := s.add(ws, user, unpack[flow.Def](pack(x.Def)), x.Purpose)
	if err != nil {
		return 0, err
	}
	for _, e := range x.Examples {
		if e.Given == nil {
			e.Given = map[string]map[string]string{}
		}
		ex := ""
		for _, l := range e.Expect {
			ex += l + "\n"
		}
		if _, err := s.a.DB.Insert("examples", Row{"workspace_id": ws, "app_id": id, "name": e.Name, "answers": pack(e.Answers), "given": pack(e.Given), "expect": ex, "day": e.Day, "created_by": user, "created_at": platform.Now()}); err != nil {
			return 0, fmt.Errorf("example: %w", err)
		}
	}
	return id, nil
}
