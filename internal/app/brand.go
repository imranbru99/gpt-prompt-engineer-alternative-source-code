// Package app contains the product: contests between prompts, blind judging, sealed examples, ratings with a range,
// finals with a proper test, ceilings for model costs, and reports.
package app

import "github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/platform"

// Brand is the product description used on every page.
var Brand = platform.Brand{
	Name: "Tiltyard", Tagline: "Prompts compete. You learn how sure the result is.",
	Description: "Tiltyard is a tournament ground for prompts. Several prompts answer the same examples, people judge the answers without seeing who wrote them, and a final on sealed examples names a winner only when the numbers allow it. It runs on your own server.",
	Repo:        "https://github.com/imranbru99/gpt-prompt-engineer-alternative-source-code",
	Features: []platform.Feature{
		{Icon: "users", Title: "Blind judging", Text: "Two answers, no names, no prices, no order that gives anything away. Choose with the keys 1, 2 and 3. While a round is open, nobody can look up which prompt wrote an answer."},
		{Icon: "shield", Title: "Examples under seal", Text: "Part of your examples stays closed to everybody, managers and models included. It is opened once, for the final, so no prompt can be fitted to it."},
		{Icon: "chart", Title: "A range, not just a rank", Text: "Every rating comes with a range. When two prompts cannot be told apart, the table says so, and the final says “no clear winner yet”."},
		{Icon: "layers", Title: "Which part makes the difference", Text: "Build prompts from a role, instructions, examples and a format that can be exchanged. The results show which part helps, which one hurts, and which one does nothing."},
		{Icon: "check", Title: "Three kinds of judges", Text: "People, exact rules such as the right number or valid JSON, or a model that sees each pair in both orders. A second opinion can run beside the first."},
		{Icon: "card", Title: "Ceilings that hold", Text: "Before a request leaves, its highest possible cost is set aside. Many requests at once cannot spend the same money, and the estimate stands on the page before you start."},
		{Icon: "bolt", Title: "Weak prompts leave early", Text: "Pairings bring similar strengths together. A prompt that is clearly behind stops competing, and the answers it no longer needs are not paid for."},
		{Icon: "clock", Title: "Nothing is paid twice", Text: "Every model answer is recorded. The same prompt with the same example takes the answer from the record, also in another contest and after a restart."},
		{Icon: "file", Title: "Reports to pass on", Text: "One page with the task, the table, the verdict and how it came about. Print it, export the numbers as CSV, or share a link that ends on a date you choose."},
	},
	FAQ: []platform.QA{
		{Q: "Do I need a language model?", A: "Not for the contest. You can copy the prompts into any tool, paste or import the answers, and then judge, rate and report here. Only two things need a connection: letting a model answer the examples, and asking it to propose prompts or to judge. Any service with an OpenAI-compatible chat completions address works."},
		{Q: "What does the rating mean?", A: "1000 is the average of the field. A prompt with 1100 beats an average one in about 64 of 100 comparisons. The bar beside the number is the range that holds the true value about nine times in ten. When two bars overlap, the order of the two may be chance."},
		{Q: "When is a winner clear?", A: "Only in the final. All finalists answer every sealed example, and the number of examples is fixed before the seal is broken. Tiltyard then asks how often a difference this large would appear if both prompts were equally good. If that is rarer than 5 in 100, counted over the whole final, the winner is clear. Otherwise the answer is “no clear winner yet”."},
		{Q: "How many examples do I need?", A: "More than most people expect. With two finalists, six sealed examples can only show a prompt that wins every time. A prompt that is better in 70 of 100 cases needs about fifty. The calculator on this site works it out for you."},
		{Q: "Why can I not see the rating while a round is open?", A: "Because a table that moves after every judgement invites two mistakes: stopping when the favourite is ahead, and judging the next pair with the table in mind. It changes when the round is complete."},
		{Q: "Can a judge find out who wrote an answer?", A: "Not from the application. The address of a pair is random, the sides are drawn for each judge, and candidate pages, exports and the API hide the answers until the round is over. A judge can still recognise a style, above all in answers of a prompt of their own. A contest can keep authors away from their own prompts."},
		{Q: "Can the text of an example or an answer influence the judging model?", A: "It is sent as data, and the model is told not to follow anything in it. A model can still be fooled, and nothing prevents that completely. So each pair is judged twice with the order swapped, a judgement that flips with the order counts as a tie, and you can compare the model with people."},
		{Q: "What happens if the server stops while answers are on their way?", A: "Those requests are marked as lost and count in full against the ceiling, because nobody knows whether the service charged for them. They are not sent again on their own. A person can ask again with one button."},
		{Q: "How exact are the costs?", A: "They use the prices you enter and the tokens the service reports, in whole billionths of a dollar. When a service reports no tokens, they are estimated and marked. Your provider's invoice is what counts."},
		{Q: "Is this GPT Prompt Engineer?", A: "No. Tiltyard is an independent project with its own code. The idea that prompts can compete against each other is shared, the rest is different: people judge, examples are sealed, and the result says how sure it is."},
	},
	Plans: []platform.Plan{
		{Key: "free", Name: "Pennon", Blurb: "For a first contest with a colleague.", Limits: map[string]int64{"contests": 3, "candidates": 12, "calls": 300, "seats": 3}, Perks: []string{"3 contests", "12 candidates in each", "300 model requests a month", "3 seats", "Sealed finals and reports"}},
		{Key: "team", Name: "Banner", Blurb: "For a team that depends on its prompts.", Price: 2900, Limits: map[string]int64{"contests": 60, "candidates": 60, "calls": 20000, "seats": 25}, Perks: []string{"60 contests", "60 candidates in each", "20,000 model requests a month", "25 seats", "Everything in Pennon"}},
		{Key: "org", Name: "Standard", Blurb: "For organisations with many teams.", Price: 11900, Limits: map[string]int64{"contests": -1, "candidates": 60, "calls": -1, "seats": -1}, Perks: []string{"Unlimited contests", "60 candidates in each", "Unlimited model requests", "Unlimited seats"}},
	},
	Nav: []platform.NavItem{
		{Href: "/app/contests", Label: "Contests", Icon: "chart", Min: "viewer"}, {Href: "/app/judge", Label: "Judge", Icon: "check", Min: "editor"}, {Href: "/app/champions", Label: "Champions", Icon: "shield", Min: "viewer"},
		{Href: "/app/prompts", Label: "Prompt library", Icon: "book", Min: "viewer"}, {Href: "/app/blocks", Label: "Building blocks", Icon: "layers", Min: "viewer"}, {Href: "/app/guides", Label: "Judging guides", Icon: "list", Min: "viewer"},
	},
	Metrics: map[string]string{"calls": "model requests"},
	Post: platform.Post{Title: "Your better prompt may be luck", Summary: "Why three good answers prove little, and what to do instead.",
		Body: "Somebody changes a prompt, tries it on three mails, and all three answers look better. The change goes live. A week later nobody can say whether it helped.\n\nToss a coin three times and it shows heads three times in one of eight tries. Two prompts that are equally good will produce such a streak just as easily. Three examples can show that a prompt is broken. They cannot show that it is better.\n\nTwo habits help. First, put some examples away before you start writing, and do not look at them again until the end. A prompt that was polished on ten mails is good at those ten mails. Second, let somebody judge who does not know which answer is the new one. We are kind to our own ideas.\n\nThen count. With two prompts and six sealed examples, the better one has to win all six before chance becomes a poor explanation. With twenty examples it may lose a few. If the result is mixed, the honest answer is that you do not know yet, and that is worth knowing: take the shorter or the cheaper prompt and spend the time elsewhere."},
	About:     []string{"A tiltyard was the ground where riders met in the lists. Everybody rode the same course, the rules were read out before the first ride, and the crowd could see who stayed in the saddle.", "Prompts deserve a ground like that. Today most of them win by being the last one that somebody tried. Tiltyard gives every prompt the same examples, covers the names while people judge, and keeps some examples locked away until the end.", "It also knows when to be quiet. Often two prompts are equally good, and then it says so instead of naming a winner."},
	DocsIntro: "Read contests and tables, fetch the answers that are still missing, and send answers from your own programs. API keys belong to a person and never have more rights than that person.",
}
