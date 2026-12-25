package app

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/contest"
	"github.com/imranbru99/gpt-prompt-engineer-alternative-source-code/internal/platform"
)

// mail is an invented message to an invented bicycle workshop, with the facts that a summary should hold.
type mail struct {
	text, bike, fault, wish, by, extra string
	safety                             bool
}

var mails = []mail{
	{"Hello, I'm Dora. The back brake on my Kestrel city bike does nothing any more, I nearly rolled into the crossing. I need it for work on Thursday. My lock is still on the frame, sorry.", "Kestrel city bike", "back brake does not work", "repair", "Thursday", "lock is still on the frame", true},
	{"Good morning! Could you give the red Marlow tourer its yearly service? We leave for the coast on 14 June. No hurry otherwise.", "red Marlow tourer", "none, yearly service", "service", "14 June", "", false},
	{"My son's 24 inch Finch has a flat tyre, front. We tried to patch it twice. Please just put a new tube in, he misses it a lot. Saturday would be great.", "24 inch Finch, child", "front tyre flat, patched twice", "new tube", "Saturday", "", false},
	{"Hi, the chain on my Orrin gravel bike jumps in the two smallest gears. I had it at another shop, they changed the chain but not the cassette. Please call before you order parts.", "Orrin gravel bike", "chain jumps in the two smallest gears, chain is new", "check the cassette", "no date", "call before ordering parts", false},
	{"Hello team, there is a crack near the bottom bracket of my Teal 3. Is it still safe to ride? I'd like an honest opinion before I spend money.", "Teal 3", "crack in the frame near the bottom bracket", "opinion before any repair", "no date", "", true},
	{"The light on our cargo bike flickers whenever we hit a bump. It's the blue Barrow, the one with the big box. We use it every day for the shop, so please do it in the morning if you can.", "blue Barrow cargo bike", "light flickers on bumps", "repair", "a morning", "in daily use for a shop", false},
	{"Hi there. I bought the Swift 8 from you in March and the saddle keeps sliding down. I weigh 95 kilos if that matters. Could be fixed while I wait?", "Swift 8, bought in March", "saddle slides down", "repair while waiting", "no date", "rider weighs 95 kg", false},
	{"My fork makes a knocking noise when I brake hard. Norden trail bike, black. I have a race on the 3rd and would like it back on the 1st.", "black Norden trail bike", "fork knocks under hard braking", "repair", "the 1st", "race on the 3rd", true},
	{"Please fit the mudguards that I left at the counter on Monday. The bike is a green Kestrel, tag 118. Pick up any time.", "green Kestrel, tag 118", "none, fit mudguards", "fit mudguards from the counter", "no date", "", false},
	{"Dear workshop, the gears of my grandmother's Holm with three speeds only stay in second. She is 81 and only needs the easy one. Do whatever is cheapest.", "Holm with three speeds", "stays in second gear", "cheapest repair, easy gear matters", "no date", "", false},
	{"Front wheel is bent after a pothole. It rubs on the brake every turn. Swift 5, silver. I am away until Friday, so no rush before then.", "silver Swift 5", "front wheel bent, rubs on the brake", "straighten or replace the wheel", "Friday", "", true},
	{"Can you put a child seat on the Marlow step-through? We bought the seat elsewhere, it is a Pip 2. If it doesn't fit, please tell me what would.", "Marlow step-through", "none, fit a child seat", "fit a Pip 2 seat or suggest another", "no date", "", false},
	{"Hello, the battery of my electric Barrow only lasts for 10 km now, it used to be 40. It is four years old. What would a new one cost?", "electric Barrow, four years old", "battery lasts 10 km instead of 40", "price of a new battery", "no date", "", false},
	{"The handlebar turns when I pull on it, the front wheel stays straight! Orrin road bike, white. Please look at it today if at all possible.", "white Orrin road bike", "handlebar turns without the wheel", "repair", "today", "", true},
	{"Hey, just a squeak. Every time I pedal, left side. It's the Finch folding bike. Drives me mad but it rides fine. Next week is fine.", "Finch folding bike", "squeaks on the left when pedalling", "find and stop the noise", "next week", "", false},
	{"I hit a car door yesterday. The bike looks all right but it pulls to the left. Teal 5, bought used. Insurance wants a written estimate by the 20th.", "Teal 5, bought used", "pulls to the left after a crash", "written estimate for the insurance", "the 20th", "", true},
	{"Could you swap the pedals for flat ones and keep my old pair in a bag? Norden road, tag 131. I come on Wednesday after five.", "Norden road, tag 131", "none, swap the pedals", "flat pedals, keep the old pair", "Wednesday after 17:00", "", false},
	{"Spokes keep breaking on the back wheel, third time this year. It's a heavy load, I deliver parcels on the grey Barrow. Maybe a stronger wheel?", "grey Barrow", "spokes of the back wheel break, third time this year", "advice on a stronger wheel", "no date", "carries parcels", true},
	{"The gear cable of my Holm touring bike has frayed, I can see single wires. It still shifts. I'm riding to work until you have time.", "Holm touring bike", "gear cable frayed, still shifts", "new cable", "no date", "in daily use", false},
	{"Hi! Tubeless milk everywhere, the rear tyre won't hold air overnight. Orrin gravel, the orange one. If the tyre is worn please put the same model on again. Tuesday?", "orange Orrin gravel bike", "rear tubeless tyre loses air overnight", "seal, or replace with the same tyre", "Tuesday", "", false},
	{"My brake levers touch the bar, both of them. Swift city bike, my daughter rides it to school. She needs it on Monday.", "Swift city bike", "both brake levers touch the bar", "repair", "Monday", "ridden to school by a child", true},
	{"Please check the kid's bike before we sell it, a small yellow Finch. We want to say honestly what is broken. Nothing urgent.", "small yellow Finch, child", "unknown, check before a sale", "list of defects", "no date", "", false},
}

func (m mail) summary(style int) string {
	more, by := "", ""
	if m.extra != "" {
		more = " (" + m.extra + ")"
	}
	if m.by != "no date" {
		by = ", " + m.by
	}
	line := m.bike + ": " + m.fault + ". Wanted: " + m.wish + by + "."
	switch style {
	case 0:
		return "The customer is writing about their " + m.bike + ". The problem is as follows: " + m.fault + ". They would like the workshop to help with this (" + m.wish + ")."
	case 1:
		return line
	case 2:
		if m.safety {
			return "SAFETY. " + line + more
		}
		return line + more
	case 3:
		x := m.extra
		if x == "" {
			x = "–"
		}
		return "Bike: " + m.bike + " | Fault: " + m.fault + " | Wanted: " + m.wish + " | By: " + m.by + " | Note: " + x
	}
	w := strings.Fields(strings.ReplaceAll(m.fault, ",", ""))
	return strings.Join(w[:min(5, len(w))], " ")
}

type line struct {
	n    int64
	what string
	each int64 // cents
}

type order struct {
	lines        []line
	ship, off    int64 // cents, percent
	slipA, slipB int   // what the first and the second prompt get wrong: 1 forgets the delivery, 2 the discount
}

var orders = []order{
	{[]line{{3, "inner tubes", 650}, {1, "pump", 2400}}, 490, 0, 0, 0}, {[]line{{2, "brake pads", 1190}}, 390, 0, 0, 0}, {[]line{{1, "saddle", 5900}, {2, "bells", 850}}, 0, 10, 2, 0}, {[]line{{4, "spokes", 120}, {1, "rim", 4450}}, 690, 0, 0, 0}, {[]line{{2, "tyres", 3295}}, 490, 5, 0, 2}, {[]line{{1, "child seat", 8900}}, 690, 0, 0, 0},
	{[]line{{5, "patch kits", 390}, {5, "tyre levers", 275}}, 390, 0, 1, 0}, {[]line{{1, "chain", 2750}, {1, "cassette", 4125}}, 0, 0, 0, 0}, {[]line{{6, "bottle cages", 795}}, 490, 15, 0, 0}, {[]line{{2, "front lights", 2199}, {1, "rear light", 1549}}, 390, 0, 0, 0}, {[]line{{1, "helmet", 6400}, {1, "lock", 3950}}, 0, 10, 0, 0}, {[]line{{3, "cables", 480}}, 390, 0, 0, 1},
	{[]line{{1, "rack", 3990}, {2, "straps", 645}}, 690, 0, 0, 0}, {[]line{{8, "reflectors", 185}}, 390, 0, 0, 0}, {[]line{{2, "mudguards", 1875}, {1, "stand", 2290}}, 490, 20, 2, 0}, {[]line{{1, "wheel", 11900}}, 1290, 0, 0, 0}, {[]line{{10, "tubes", 610}}, 0, 8, 0, 0}, {[]line{{2, "grips", 1420}, {1, "stem", 3380}}, 490, 5, 0, 2},
}

func cents(n int64) string { return fmt.Sprintf("%d.%02d", n/100, n%100) }

func (o order) text(i int) string {
	s := []string{}
	for _, l := range o.lines {
		s = append(s, fmt.Sprintf("%d %s at %s each", l.n, l.what, cents(l.each)))
	}
	t := "Order " + itoa(int64(4100+i*7)) + ". Please send me " + strings.Join(s, " and ") + "."
	if o.off > 0 {
		t += fmt.Sprintf(" You promised me %d percent off the goods.", o.off)
	}
	if o.ship > 0 {
		return t + " Delivery is " + cents(o.ship) + "."
	}
	return t + " I will collect it myself."
}

func (o order) sums(slip int) (goods, off, ship, total int64) {
	for _, l := range o.lines {
		goods += l.n * l.each
	}
	off, ship = (goods*o.off+50)/100, o.ship
	if slip == 1 {
		ship = 0
	}
	if slip == 2 {
		off = 0
	}
	return goods, off, ship, goods - off + ship
}

func (o order) answer(style int) string {
	if style == 0 {
		_, _, _, t := o.sums(o.slipA)
		return cents(t)
	}
	slip := 0
	if style == 1 {
		slip = o.slipB
	}
	g, off, ship, t := o.sums(slip)
	s := "| Goods | Discount | Delivery |\n|---|---|---|\n| " + cents(g) + " | " + cents(off) + " | " + cents(ship) + " |"
	if style == 1 {
		s = "Goods: " + cents(g)
		if off > 0 {
			s += "\nDiscount: " + cents(off)
		}
		if ship > 0 {
			s += "\nDelivery: " + cents(ship)
		}
	}
	return s + "\n\nTotal: " + cents(t)
}

// subject is an invented newsletter with subject lines of four kinds.
type subject struct{ about, gain, gainLong, ask, askLong string }

var subjects = []subject{
	{"Free brake check for all customers, every Saturday in March.", "Free brake check on Saturdays", "Free brake check every Saturday in March, no appointment needed", "Do your brakes still bite?", "Do your brakes still bite after a winter on salted roads?"},
	{"New rental bikes for families: cargo bike or trailer, 35 a day.", "Cargo bike for a day: 35", "Take the whole family out: cargo bike or trailer for 35 a day", "Room for two children?", "Where do the children sit on your next bike tour?"},
	{"The shop moves on 2 May to 14 Mill Lane, two streets away.", "New address from 2 May: 14 Mill Lane", "From 2 May you will find us two streets away, at 14 Mill Lane", "Know where we are in May?", "Will you still find us after we move on 2 May?"},
	{"Evening class: mend a flat tyre yourself, 12 places, 10 April.", "Mend a flat yourself, 10 April", "Learn to mend a flat tyre yourself: evening class on 10 April, 12 places", "Can you mend a flat?", "What do you do when your tyre goes flat ten kilometres from home?"},
	{"Used city bikes, checked and with one year of guarantee, from 180.", "Used city bikes from 180, one year of guarantee", "Checked city bikes from 180, and we stand by them for a year", "A good used bike for 180?", "Can a used bike for 180 be any good, and how would you know?"},
	{"Winter storage: we keep your bike dry from November to March for 40.", "Your bike stays dry until March for 40", "We keep your bike dry from November to March, for 40 in total", "Where does your bike sleep?", "Where does your bike spend the winter while you take the bus?"},
	{"Our workshop is closed from 5 to 12 August. Bring repairs before the 1st.", "Repairs before the 1st, then we close for a week", "Bring your repairs before 1 August, because we close from the 5th to the 12th", "Anything to repair before August?", "Is there anything we should repair before our break in August?"},
	{"Trade in your old helmet and get 15 percent off a new one until 30 June.", "Old helmet in, 15 percent off a new one", "Bring your old helmet until 30 June and save 15 percent on a new one", "How old is your helmet?", "How old is your helmet, and would it still protect you?"},
	{"Group ride to the lake on 21 May, 32 km, slow pace, cake at the end.", "32 km, slow, with cake: 21 May", "Ride with us to the lake on 21 May: 32 slow kilometres and a cake", "Cake after 32 km?", "Would you ride 32 slow kilometres for a piece of cake?"},
	{"Electric bikes: free test ride of an hour, any weekday morning.", "One hour on an electric bike, free", "Try an electric bike for a free hour on any weekday morning", "Ever tried an electric bike?", "Have you ever climbed a hill on an electric bike without sweating?"},
	{"Children's bikes can be swapped for a larger one, we take the old one back.", "They grow, we swap the bike", "When your child grows, we take the small bike back and swap it for a larger one", "Knees at the handlebar?", "Do your child's knees already touch the handlebar?"},
	{"Late opening on Thursdays until 20:00 from 1 September.", "Thursdays until 20:00 from 1 September", "From 1 September we are open until 20:00 on every Thursday", "Too late after work?", "Do we always close just before you get here after work?"},
}

type seeder struct {
	*yard
	ws   int64
	who  map[string]int64
	rng  *rand.Rand
	plan platform.Plan
}

// Seed fills the demo workspace. Every text, name and number in it is invented.
func Seed(a *platform.App, ws, owner int64) error {
	s := &seeder{yard: newYard(context.Background(), a), ws: ws, who: map[string]int64{"owner": owner}, rng: contest.Rand(2026, 1), plan: a.Brand.Plans[2]}
	ms, err := a.DB.All("SELECT user_id,role FROM members WHERE workspace_id=?", ws)
	if err != nil {
		return err
	}
	for _, m := range ms {
		s.who[m.S("role")] = m.I("user_id")
	}
	if err := a.SetSetting("sample_workspace", itoa(ws)); err != nil {
		return err
	}
	for _, f := range []func() error{s.library, s.orders, s.mails, s.subjects} {
		if err := f(); err != nil {
			return err
		}
	}
	if _, err := a.DB.Run("DELETE FROM notifications WHERE title LIKE 'Practice round%'"); err != nil {
		return err
	}
	_, err = a.DB.Run("UPDATE notifications SET created_at=created_at-86400*3")
	return err
}

func (s *seeder) library() error {
	for i, r := range []struct {
		table string
		row   Row
	}{
		{"guides", Row{"title": "Notes for the workshop", "body": "The mechanic reads it standing at the bench.\n1. The bike can be found.\n2. The fault is named, nothing is invented.\n3. Dangers come first.\n4. Dates and wishes are there.\nShorter is better only if nothing is missing."}},
		{"guides", Row{"title": "Subject lines", "body": "Would you open this mail?\nThe offer is recognisable and true. No capital letters for effect, no pressure."}},
		{"blocks", Row{"title": "One line only", "slot": "format", "body": "Answer with one line and nothing else."}},
		{"blocks", Row{"title": "Nothing invented", "slot": "instructions", "body": "Use only what the text says. If something is missing, leave it out."}},
		{"blocks", Row{"title": "Workshop colleague", "slot": "role", "body": "You work at the counter of a bicycle workshop and write notes for the mechanics."}},
		{"prompts", Row{"title": "Reply to a complaint", "topic": "Customer mail", "result": "Not tested yet", "body": "Write a short reply to this complaint. Name what went wrong, say what happens next, promise nothing that is not decided.\n\n{{input}}"}},
	} {
		r.row["workspace_id"], r.row["created_by"], r.row["created_at"] = s.ws, s.who["owner"], platform.Now()-int64(30-i)*86400
		if _, err := s.a.DB.Insert(r.table, r.row); err != nil {
			return err
		}
	}
	return nil
}

func (s *seeder) start(by string, r Row, rules contest.Rules, es []example, seal int) (Row, error) {
	b, _ := json.Marshal(rules)
	r["workspace_id"], r["created_by"], r["created_at"], r["updated_at"], r["rules"], r["seed"] = s.ws, s.who[by], platform.Now(), platform.Now(), string(b), int64(20260)+int64(len(es))
	var con Row
	err := s.change(func(t store) error {
		id, err := t.Insert("yard_contests", r)
		if err != nil {
			return err
		}
		if con, err = s.load(t, s.ws, id); err != nil {
			return err
		}
		return s.addExamples(t, con, es, seal)
	})
	return con, err
}

func (s *seeder) enter(con Row, by, label, body, note string, parent int64) (int64, error) {
	id := int64(0)
	err := s.change(func(t store) (err error) {
		id, err = s.addCandidate(t, con, s.plan, Row{"label": label, "body": body, "note": note, "author_id": s.who[by], "parent_id": parent})
		return err
	})
	return id, err
}

// with runs one step on the current state of a contest.
func (s *seeder) with(id int64, fn func(t store, con Row) error) error {
	return s.change(func(t store) error {
		con, err := s.load(t, s.ws, id)
		if err != nil {
			return err
		}
		return fn(t, con)
	})
}

// answer fills the open round with prepared texts.
func (s *seeder) answer(id int64, text func(cand int64, n int) string) error {
	return s.with(id, func(t store, con Row) error {
		r, err := openRound(t, id)
		if err != nil || r == nil {
			return err
		}
		rs, err := t.All("SELECT q.c,q.e,e.n FROM ("+needed+") q JOIN yard_examples e ON e.id=q.e WHERE NOT EXISTS(SELECT 1 FROM yard_answers w WHERE w.candidate_id=q.c AND w.example_id=q.e) ORDER BY e.n,q.c", r.I("id"), con.S("decides"))
		if err != nil {
			return err
		}
		for _, q := range rs {
			if err := s.putAnswer(t, con, q.I("c"), q.I("e"), text(q.I("c"), int(q.I("n"))-1), "imported", 0); err != nil {
				return err
			}
		}
		return s.settle(t, con)
	})
}

// vote lets the demo judges decide the open round. good says how much a judge likes an answer. The last pairs can stay open.
func (s *seeder) vote(id int64, judges []string, good func(cand int64, n int, judge string) float64, why func(better, worse int64) string, leave int) error {
	return s.with(id, func(t store, con Row) error {
		ps, err := t.All("SELECT p.*,e.n FROM yard_pairs p JOIN yard_rounds r ON r.id=p.round_id AND r.status='open' JOIN yard_examples e ON e.id=p.example_id WHERE p.contest_id=? AND p.people='open' ORDER BY p.id", id)
		if err != nil {
			return err
		}
		for _, p := range ps[:max(0, len(ps)-leave)] {
			for _, j := range judges {
				a, b, n := p.I("a_id"), p.I("b_id"), int(p.I("n"))-1
				d := good(a, n, j) - good(b, n, j) + s.rng.NormFloat64()*0.35
				side, reason := "tie", ""
				if d > 0.25 {
					side, reason = "a", why(a, b)
				} else if d < -0.25 {
					side, reason = "b", why(b, a)
				}
				if s.rng.IntN(3) > 0 {
					reason = ""
				}
				if _, err := t.Insert("yard_votes", Row{"workspace_id": s.ws, "contest_id": id, "pair_id": p.I("id"), "kind": "person", "user_id": s.who[j], "side": side, "reason": reason, "created_at": platform.Now()}); err != nil {
					return err
				}
			}
			if int64(len(judges)) >= con.I("judges") {
				if _, err := t.Run("UPDATE yard_pairs SET people='done' WHERE id=?", p.I("id")); err != nil {
					return err
				}
			}
		}
		return s.settle(t, con)
	})
}

// age moves a contest into the past, so that its log reads like days of work.
func (s *seeder) age(id, first, step int64) error {
	begin := platform.Now() - first
	ls, err := s.a.DB.All("SELECT id FROM yard_log WHERE contest_id=? ORDER BY id", id)
	if err != nil {
		return err
	}
	last := begin
	for i, l := range ls {
		last = min(begin+int64(i)*step, platform.Now()-600)
		if _, err := s.a.DB.Run("UPDATE yard_log SET created_at=? WHERE id=?", last, l.I("id")); err != nil {
			return err
		}
	}
	for _, q := range []string{"UPDATE yard_contests SET created_at=?2,updated_at=?3,champion_at=CASE WHEN champion_id>0 THEN ?3 ELSE 0 END WHERE id=?1", "UPDATE yard_examples SET created_at=?2,opened_at=CASE WHEN opened_at>0 THEN ?3 ELSE 0 END WHERE contest_id=?1", "UPDATE yard_rounds SET created_at=?2,done_at=CASE WHEN done_at>0 THEN ?3 ELSE 0 END WHERE contest_id=?1"} {
		if _, err := s.a.DB.Run(q, id, begin, last); err != nil {
			return err
		}
	}
	_, err = s.a.DB.Run("UPDATE yard_candidates SET created_at=? WHERE contest_id=?", begin, id)
	return err
}

const safetyFirst = "Write one line for the workshop: the bike, the fault, what the customer wants, and the date. If brakes, steering, wheels, fork or frame are affected, begin with the word SAFETY. Add in brackets what the mechanic has to know.\n\n{{input}}"

func (s *seeder) mails() error {
	es := []example{}
	for _, m := range mails {
		es = append(es, example{input: m.text})
	}
	con, err := s.start("manager", Row{"title": "Customer mail to workshop note", "task": "Turn a customer's mail into one line that the mechanic reads at the bench.", "good": "The bike can be found, the fault is named, nothing is invented. Dangers come first. Dates and wishes are there.", "decides": "people", "judges": 3, "per_round": 6, "price_in": 150, "price_out": 600}, contest.Rules{}, es, 10)
	if err != nil {
		return err
	}
	id, num, ids := con.I("id"), map[int64]int{}, []int64{}
	for i, c := range [][4]string{
		{"manager", "Plain request", "Summarise this customer mail for our workshop.\n\n{{input}}", "What we used until now."},
		{"editor", "One line", "Write one line for the workshop: the bike, the fault, what the customer wants, and the date.\n\n{{input}}", ""},
		{"editor", "Safety first", safetyFirst, "Mechanics asked for dangers at the start."},
		{"owner", "Fixed form", "Fill in this form and write nothing else.\nBike: … | Fault: … | Wanted: … | By: … | Note: …\nWrite – where the mail says nothing.\n\n{{input}}", ""},
		{"manager", "Five words", "Describe the fault in at most five words.\n\n{{input}}", "As short as possible."},
	} {
		parent := int64(0)
		if i == 2 {
			parent = ids[1]
		}
		x, err := s.enter(con, c[0], c[1], c[2], c[3], parent)
		if err != nil {
			return err
		}
		ids, num[x] = append(ids, x), i
	}
	text := func(c int64, n int) string { return mails[n].summary(num[c]) }
	good := func(c int64, n int, judge string) float64 {
		v := []float64{-0.5, 0.45, 0.75, 0.3, -1}[num[c]]
		if num[c] == 2 && (mails[n].safety || mails[n].extra != "") {
			v += 0.6
		}
		if num[c] == 3 && judge == "manager" {
			v += 0.25 // likes forms
		}
		return v
	}
	why := func(b, _ int64) string {
		return []string{"Whole sentences, but nothing I can use at the bench.", "Everything in one line.", "It says what matters first.", "I find each fact at the same place.", ""}[num[b]]
	}
	all := []string{"owner", "manager", "editor"}
	play := func() error {
		if err := s.answer(id, text); err != nil {
			return err
		}
		return s.vote(id, all, good, why, 0)
	}
	for range 3 {
		if err := s.with(id, s.practice); err != nil {
			return err
		}
		if err := play(); err != nil {
			return err
		}
	}
	if err := s.with(id, func(t store, con Row) error { return s.openFinal(t, con, []int64{ids[2], ids[3]}) }); err != nil {
		return err
	}
	if err := play(); err != nil {
		return err
	}
	if s.a.DB.Int("SELECT champion_id FROM yard_contests WHERE id=?", id) == ids[2] {
		if _, err := s.a.DB.Insert("prompts", Row{"workspace_id": s.ws, "created_by": s.who["owner"], "created_at": platform.Now() - 86400, "title": "Workshop note, safety first", "topic": "Customer mail", "result": "Champion of “" + con.S("title") + "”", "body": safetyFirst}); err != nil {
			return err
		}
	}
	return s.age(id, 9*86400, 36000)
}

func (s *seeder) orders() error {
	es := []example{}
	for i, o := range orders {
		_, _, _, t := o.sums(0)
		es = append(es, example{input: o.text(i), expected: cents(t)})
	}
	con, err := s.start("editor", Row{"title": "Total of an order", "task": "Read an order that came by mail and give the amount to pay.", "good": "The last number is the amount to pay, correct to the cent.", "decides": "rules", "per_round": 5, "price_in": 150, "price_out": 600}, contest.Rules{Number: true, Within: "0"}, es, 8)
	if err != nil {
		return err
	}
	id, num, ids := con.I("id"), map[int64]int{}, []int64{}
	for i, c := range [][3]string{
		{"Only the number", "Work out the amount to pay. Answer with the number only.\n\n{{input}}", "Cheapest answer."},
		{"Step by step", "Work out the amount to pay. Write down goods, discount and delivery, then the total on the last line.\n\n{{input}}", ""},
		{"Table first", "Make a table with goods, discount and delivery. Then write the total on the last line.\n\n{{input}}", "Longest answer."},
	} {
		x, err := s.enter(con, "editor", c[0], c[1], c[2], 0)
		if err != nil {
			return err
		}
		ids, num[x] = append(ids, x), i
	}
	text := func(c int64, n int) string { return orders[n].answer(num[c]) }
	for range 2 {
		if err := s.with(id, s.practice); err != nil {
			return err
		}
		if err := s.answer(id, text); err != nil {
			return err
		}
	}
	if err := s.with(id, func(t store, con Row) error { return s.openFinal(t, con, ids) }); err != nil {
		return err
	}
	if err := s.answer(id, text); err != nil {
		return err
	}
	return s.age(id, 20*86400, 50000)
}

func (s *seeder) subjects() error {
	es := []example{}
	for _, x := range subjects {
		es = append(es, example{input: x.about})
	}
	con, err := s.start("owner", Row{"title": "Subject lines for the newsletter", "task": "Write the subject line for a newsletter of a bicycle shop.", "good": "Would you open this mail? The offer is recognisable and true.", "decides": "people", "judges": 2, "per_round": 4, "price_in": 150, "price_out": 600}, contest.Rules{Longest: 50}, es, 4)
	if err != nil {
		return err
	}
	id := con.I("id")
	if err = s.change(func(t store) error {
		for _, p := range [][3]string{
			{"role", "Shop", "You write e-mails for a bicycle shop."}, {"role", "Workbench", "You are the mechanic of a bicycle shop and write from the workbench. Begin with “From the workbench:”."},
			{"instructions", "Say the gain", "Write a subject line that says what the reader gets."}, {"instructions", "Ask", "Write a subject line that asks the reader a question."},
			{"format", "Short", "At most 50 characters."}, {"format", "Free length", "Use as many words as you need."},
		} {
			if _, err := t.Insert("yard_parts", Row{"workspace_id": s.ws, "contest_id": id, "slot": p[0], "label": p[1], "body": p[2], "created_at": platform.Now()}); err != nil {
				return err
			}
		}
		_, _, err := s.build(t, con, s.plan, s.who["owner"], 8)
		return err
	}); err != nil {
		return err
	}
	cs, err := s.a.DB.All("SELECT id,label FROM yard_candidates WHERE contest_id=?", id)
	if err != nil {
		return err
	}
	bench, ask, short := map[int64]bool{}, map[int64]bool{}, map[int64]bool{}
	for _, c := range cs {
		x := c.I("id")
		bench[x], ask[x], short[x] = strings.Contains(c.S("label"), "Workbench"), strings.Contains(c.S("label"), "Ask"), strings.Contains(c.S("label"), "Short")
	}
	text := func(c int64, n int) string {
		x := subjects[n]
		out := map[[2]bool]string{{false, true}: x.gain, {false, false}: x.gainLong, {true, true}: x.ask, {true, false}: x.askLong}[[2]bool{ask[c], short[c]}]
		if bench[c] {
			out = "From the workbench: " + out
		}
		return out
	}
	good := func(c int64, _ int, _ string) float64 {
		return 0.2*float64(btoi(short[c])) - 0.55*float64(btoi(ask[c])) - 0.15*float64(btoi(bench[c]))
	}
	why := func(b, w int64) string {
		switch {
		case ask[w] && !ask[b]:
			return "I know at once what it is about."
		case bench[w] && !bench[b]:
			return "The other one wastes its beginning on the sender."
		case short[b] && !short[w]:
			return "Fits on a phone."
		}
		return "Sounds friendlier."
	}
	for i := range 3 {
		if err := s.with(id, s.practice); err != nil {
			return err
		}
		if err := s.answer(id, text); err != nil {
			return err
		}
		judges, leave := []string{"manager", "editor"}, 0
		if i == 2 { // the last round waits for judges
			judges, leave = judges[:1], 6
		}
		if err := s.vote(id, judges, good, why, leave); err != nil {
			return err
		}
	}
	return s.age(id, 3*86400, 15000)
}
