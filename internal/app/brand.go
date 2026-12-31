package app

import "github.com/imranbru99/mindstudio-alternative-source-code/internal/platform"

// Brand is the product description used on every page.
var Brand = platform.Brand{
	Name: "Counterfoil", Tagline: "Small apps for other people, built by the people who know the work",
	Description: "Counterfoil is self-hosted software for small question-and-answer apps. Somebody who knows the work builds a guided form or conversation, tests it with examples, has a colleague check it, and gives it to customers or colleagues by link.",
	Repo:        "https://github.com/imranbru99/mindstudio-alternative-source-code",
	Features: []platform.Feature{
		{Icon: "file", Title: "An editor beside the real page", Text: "On the left the screens, in the middle a plain form, on the right the page as visitors see it. It changes while you type, before anything is saved."},
		{Icon: "list", Title: "Eleven kinds of questions and texts", Text: "Text, number, one or several of several, yes or no, date, address, document, file. With limits, decimals and conditions. Shown page by page as a form, or one by one as a conversation."},
		{Icon: "chart", Title: "Exact steps", Text: "Formulas with exact decimals and dates, look-ups in your tables, conditions, texts with values. A condition can only look back, so nothing runs in circles, and the editor says so before a visitor finds out."},
		{Icon: "bolt", Title: "A language model where it helps", Text: "A model fills in named fields: a choice, a number, a text. An answer in another form is refused. Without a model, choices follow your words and texts are the ones you prepared, and the page says so."},
		{Icon: "book", Title: "Answers with their place", Text: "Apps search in your papers and show the passage and its heading. Sentences of a model without a valid passage are left out."},
		{Icon: "check", Title: "Examples and a second look", Text: "Invented visitors say what has to come out. A version is released when all of them pass and somebody who did not work on it has looked. Going back takes one click."},
		{Icon: "share", Title: "Link, website, team or API", Text: "Give away a link, put the app into the websites you name, open it for certain mail addresses or signed-in colleagues only, or call it from your own programs."},
		{Icon: "shield", Title: "Clear about answers", Text: "The first page says who reads the answers and when they are deleted. Every visitor has a private link and a button that deletes answers, files and result at once."},
		{Icon: "card", Title: "Limits that hold", Text: "Starts per visitor and per day, and a ceiling per month for the language model. When it is reached, visitors see a friendly page or the prepared text, not a bill for you."},
		{Icon: "users", Title: "See where people give up", Text: "Each page shows how many reached it and how many went no further. Only daily counts are kept, without cookies for visitors and without other services."},
		{Icon: "globe", Title: "One app, several languages", Text: "Fixed texts come in English, German, Spanish, Bengali and Arabic, also from right to left. You translate your own words side by side."},
		{Icon: "home", Title: "A window for the company", Text: "All released apps in one place, with purpose, the person who answers for each, and the date when somebody last checked that it is still right."},
	},
	FAQ: []platform.QA{
		{Q: "Do I have to program?", A: "No. You choose kinds of questions and steps and fill in forms. For calculations you write formulas such as hours * 42, similar to a spreadsheet. If you have never done that, plan an evening to get used to it."},
		{Q: "Do I need a language model?", A: "No. Questions, calculations, tables, documents, sharing and numbers work without one. Three of the ten starters have a step for a model, and they work with prepared texts until you connect one that speaks the common chat completions format."},
		{Q: "Can a visitor talk the model into something?", A: "A visitor can influence what a model writes. What they cannot do is change the app, reach other answers or start steps: a model has no tools here and can only fill in the fields you named. Decide by exact steps whatever must not be negotiable."},
		{Q: "Who can read what visitors answer?", A: "Nobody, managers, or the team of the app. You decide it before the release, visitors read it on the first page, and a later change does not open older answers."},
		{Q: "What happens to people who are in the middle when I release a version?", A: "They finish with the version they began with. New visitors get the new one."},
		{Q: "What if the server restarts while a request is out?", A: "Requests to a model and messages to other systems are not sent a second time. The app goes on with the prepared text, or tells the visitor that it cannot go on."},
		{Q: "Is the mail door a real login?", A: "It proves that somebody can read a mailbox on your list, with a code that is valid for 20 minutes. It is right for a small circle. For anything sensitive, choose the door for signed-in people."},
		{Q: "Is Counterfoil the same as MindStudio?", A: "No. It is an independent project with its own code and has no connection to MindStudio."},
	},
	Plans: []platform.Plan{
		{Key: "free", Name: "Single", Blurb: "For the first apps.", Limits: map[string]int64{"apps": 3, "runs": 300, "asks": 100, "tables": 10, "papers": 10, "seats": 3}, Perks: []string{"3 apps", "300 starts a month", "100 requests to your model", "3 seats"}},
		{Key: "roll", Name: "Roll", Blurb: "For a company with several teams.", Price: 2400, Limits: map[string]int64{"apps": 40, "runs": 10000, "asks": 5000, "tables": 200, "papers": 200, "seats": 25}, Perks: []string{"40 apps", "10,000 starts a month", "5,000 requests to your model", "25 seats"}},
		{Key: "crate", Name: "Crate", Blurb: "For agencies and large companies.", Price: 12900, Limits: map[string]int64{"apps": -1, "runs": -1, "asks": -1, "tables": -1, "papers": -1, "seats": -1}, Perks: []string{"Unlimited apps", "Unlimited starts", "Unlimited requests to your model", "Unlimited seats"}},
	},
	Nav: []platform.NavItem{
		{Href: "/app/apps", Label: "Apps", Icon: "layers", Min: "viewer"}, {Href: "/app/answers", Label: "Answers", Icon: "mail", Min: "editor"}, {Href: "/app/window", Label: "Window", Icon: "globe", Min: "viewer"}, {Href: "/app/tables", Label: "Tables", Icon: "list", Min: "viewer"}, {Href: "/app/papers", Label: "Papers", Icon: "book", Min: "viewer"}, {Href: "/app/connections", Label: "Connections", Icon: "plug", Min: "viewer"},
	},
	Metrics:   map[string]string{"runs": "starts of apps", "asks": "requests to a language model"},
	About:     []string{"A counterfoil is the part of a ticket that stays behind. Whoever hands out the ticket can later say what it was for. That is the idea of this software: small apps are quick to give away, and somebody has to be able to answer for them.", "In every company there are people who are asked the same thing every week. What does it cost, does it fit, which form do I need. They know the answer, and it depends on four or five questions. With Counterfoil they write these questions down once, try them with invented visitors, and hand out a link instead of an afternoon."},
	DocsIntro: "Start released apps from your own programs, read results and numbers, and keep tables and papers up to date with a workspace key.",
	Post: platform.Post{Title: "How to turn a question you are asked every week into a small app", Summary: "Five steps from “it depends” to a link that answers for you, with the mistakes people usually make.", Body: `Most small apps begin with the words “it depends”. A colleague asks what a move costs, and you ask back: how many rooms, which floor, is there a lift? After the fourth question you know the price. Those four questions are the app.

## 1. Write down the answer first

Begin with the page that people should end up with. For a price that is one number, what is in it, and what it does not include. Everything that is not needed for this page need not be asked.

## 2. Ask only what changes the result

Go through your questions and imagine two different answers. If the result stays the same, take the question out. Ask about the lift only when somebody does not live on the ground floor.

## 3. Put numbers into a table, not into a formula

Prices change, formulas rarely do. If the hourly rate stands in a table, a colleague can change it next year without understanding the app.

## 4. Invent visitors who annoy you

The friendly case works anyway. Write down the person who wants to move tomorrow, the one on the ninth floor, and the one who enters the dates the wrong way round. Say what should come out for each of them. From then on they are checked before every release.

## 5. Let somebody else look

You no longer see what is missing, because you know it. A colleague who tries the app for five minutes usually finds the sentence that nobody understands.

## Where a language model helps, and where it does not

A model is good at sorting a free text into one of your drawers, and at a friendly paragraph. It is not good at your prices. Let it choose the drawer, and let the table say what is in it.`},
}
