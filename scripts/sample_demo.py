"""Two workspaces for showing Mila to someone: a person's life (personal-demo)
and a bicycle shop opening a second store (business-demo).

Both are written with dates as they fall around 2026-12-02, the day they were
made for, and moved by --today: every date is so many days from that day.
sample-data.py's Workspace does the writing; this module only says what is in
them. Its pictures and files come from sample_pictures.py and
sample_files.py, and the JPEG, audio and video from scripts/sample-media.
"""

from __future__ import annotations

import datetime as dt
import hashlib

import sample_files as sf
import sample_pictures as sp

# The day the dates below are written for: each moves with --today.
DESIGN = dt.date(2026, 12, 2)


def demo_class(sd):
    """sample-data.py's Workspace, taking dates as the calendar days they are around DESIGN."""

    class Demo(sd.Workspace):
        def off(self, d):
            """A day as days from today: a date string, or a whole number already."""
            if d is None or isinstance(d, (int, float)):
                return d
            return (dt.date.fromisoformat(d) - DESIGN).days

        def back(self, d, salt: str = "") -> float:
            """How long ago, in days, something on day d happened: in the working day, never after now."""
            if isinstance(d, (int, float)):
                return d
            h = int(hashlib.sha256((str(d) + salt).encode()).hexdigest()[:6], 16)
            return max(-self.off(d), 0) + 0.08 + (h % 9) / 30

        def task(self, title: str, *, start=None, due=None, done=None, created=None, logged=(), comments=(),
                 my_day_on=0, **kw) -> str:
            if done is not None:
                kw["done_days"] = self.back(done, title)
            if created is not None:
                kw["created_days"] = self.back(created, "made " + title)
            return super().task(
                title, start=self.off(start), due=self.off(due), my_day_on=self.off(my_day_on),
                logged=[(self.off(e[0]), *e[1:]) for e in logged],
                comments=[(c[0], self.back(c[1], c[0][:20]), *c[2:]) for c in comments], **kw)

        def comment(self, task: str, body: str, days, who=None) -> str:
            return super().comment(task, body, self.back(days, body[:20]), who)

        def repeating(self, title: str, rule: str, *, past_dues=(), **kw) -> str:
            return super().repeating(title, rule, past_dues=[self.off(d) for d in past_dues], **kw)

        def remind(self, day, clock: str) -> dict:
            return self.remind_at(self.off(day), clock)

        def remind_ahead(self, due, clock: str, minutes: int) -> dict:
            return self.remind_before(self.off(due), clock, minutes)

        def log(self, task: str, day, minutes: int, note: str = "", who=None) -> str:
            return self.log_time(task, self.off(day), minutes, note, who)

        def ref(self, view: str, name: str) -> str:
            """A link to a saved view, as a page holds one after its marker."""
            return f"[{name}](/views/{view})"

        def picture(self, page: str, name: str, data: bytes, size: int, side: str, caption: str = "") -> str:
            """An image attached to a page, as Markdown with its size, side and caption."""
            mime = {"png": "image/png", "jpg": "image/jpeg", "webp": "image/webp", "svg": "image/svg+xml"}[name.rsplit(".", 1)[1]]
            self.page_file(page, name, mime, data)
            return "{img:%s}<!-- mila:image %d %s -->%s" % (name, size, side, f"\n*{caption}*" if caption else "")

        def set_body(self, page: str, body: str) -> None:
            """Gives a page made earlier its body, once what it shows (pictures, views) exists."""
            for r in self.rows:
                if r["entity"] == "page" and r["id"] == page:
                    r["fields"]["body"] = body
            title, project, _ = self.page_info[page]
            self.page_info[page] = (title, project, body)

    return Demo


def labels(w, items: list[tuple[str, str]]) -> dict[str, str]:
    return {n: w.label(n, c) for n, c in items}


def tpl_label(w, L: dict, name: str, color: str) -> dict:
    return dict(id=L[name], name=name, color=color)


# A person's life.

def personal(sd, today: dt.date, now: dt.datetime, rng) -> object:
    """Dana's life: six months back and three ahead, kept by one person."""
    Demo = demo_class(sd)
    w = Demo("Dana's life", "personal-demo", today, now, rng, [("Dana Okafor", "owner")])
    EXPORTER = sd.EXPORTER

    L = labels(w, [
        ("Effort: Quick", "green"), ("Effort: An afternoon", "amber"), ("Effort: A weekend", "red"),
        ("errand", "teal"), ("waiting", "orange"), ("bills", "lime"), ("with Sam", "pink"),
        ("appointment", "cyan"), ("online", "blue"), ("someday", "purple")])
    quick, afternoon, weekend = L["Effort: Quick"], L["Effort: An afternoon"], L["Effort: A weekend"]

    # Fields every project has.
    cost = w.field("Cost", "number")
    vendor = w.field("Vendor", "text")
    link = w.field("Link", "url")
    paid = w.field("Paid", "checkbox")

    # The kitchen.
    kitchen = w.project("Kitchen renovation", icon="lucide:hammer", color="orange",
                        description="Taking out the wall to the dining room: new cabinets, quartz counters, tile and lighting. "
                                    "Hollins & Vega Builders (Rafael Vega) is the contractor; Sam and I do the packing, painting and shelves. Budget $51,000: $31,400 for the contractor, the rest materials and permits.",
                        statuses=[("Planning", "backlog"), ("Scheduled", "todo"), ("In progress", "in-progress"),
                                  ("Waiting on contractor", "in-progress"), ("Done", "done"), ("Dropped", "canceled")])
    phase, PH = w.choices("Phase", ["Design", "Permits", "Demolition", "Rough-in", "Cabinets", "Counters", "Finishes"], project=kitchen)
    budget = w.field("Budget", "number", project=kitchen)
    actual = w.field("Actual", "number", project=kitchen)
    contractor = w.field("Contractor", "text", project=kitchen)
    quote = w.field("Quote", "url", project=kitchen)
    approved = w.field("Approved", "checkbox", project=kitchen)
    inspection = w.field("Inspection", "date", project=kitchen)
    materials, MAT = w.choices("Materials", ["Wood", "Quartz", "Tile", "Paint", "Fixtures", "Electrical"], multi=True, project=kitchen)
    signed = w.field("Signed off by", "user", project=kitchen)

    def k(title, ph, **kw):
        vals = kw.pop("values", {})
        vals[phase] = PH[ph]
        return w.task(title, project=kitchen, values=vals, **kw)

    HV = "Hollins & Vega Builders"
    measure = k("Measure the kitchen and draw the layout", "Design", start="2026-06-06", due="2026-06-08", done="2026-06-08",
                estimate=180, logged=[("2026-06-06", 120, "Measuring, twice"), ("2026-06-07", 95, "Layout on graph paper")],
                labels=[afternoon], created="2026-06-01",
                notes="Room is 13 ft 2 in by 11 ft 6 in before the wall comes out. The layout is in Files, Kitchen renovation, Plans.")
    quotes = k("Get three contractor quotes", "Design", start="2026-06-08", due="2026-06-26", done="2026-06-24", estimate=240, created="2026-06-02",
               checklist=[("Hollins & Vega Builders", True), ("Brightline Remodeling", True), ("Oak & Iron Home", True)],
               logged=[("2026-06-12", 90, "Walkthrough with Rafael"), ("2026-06-16", 75, "Walkthrough with Brightline"), ("2026-06-19", 60, "Oak & Iron")],
               values={quote: "https://example.com/quotes/kitchen-2026"},
               comments=[("Three quotes in:\n\n| Contractor | Quote | Start |\n| --- | ---: | --- |\n| Hollins & Vega | $31,400 | Sept 1 |\n| Brightline | $36,900 | Oct 15 |\n| Oak & Iron | $28,700 | \"Spring\" |\n\nOak & Iron is cheapest but won't commit to a date.", "2026-06-24")])
    pick = k("Pick the contractor", "Design", due="2026-06-29", done="2026-06-29", waits=[quotes], priority="high", created="2026-06-20",
             values={contractor: HV, approved: True, cost: 31400, signed: EXPORTER},
             comments=[("Going with **Hollins & Vega**. Mid-range on price, and the only one with a real schedule. Notes in {p:Renovation notes#Quotes}.", "2026-06-29")])
    k("Move the window over the sink", "Design", status="Dropped", done="2026-07-02", due="2026-07-02", created="2026-06-10",
      notes="Would have added about $6,000 and a structural engineer. The window stays where it is.")
    cabinets = k("Choose cabinets", "Design", start="2026-07-01", due="2026-07-20", done="2026-07-18", estimate=300, created="2026-06-25",
                 values={budget: 12400, actual: 12850, vendor: "Northfield Cabinetry", materials: [MAT["Wood"]], approved: True, cost: 12850, paid: True,
                         link: "https://example.com/northfield/order/88142"},
                 logged=[("2026-07-05", 120, "Showroom"), ("2026-07-11", 90, "Picked the door style")],
                 comments=[("Shaker doors, painted *Harbor Blue* on the lowers and white uppers. Lead time is **eight weeks**, so the order has to go in by July 20.", "2026-07-11"),
                           ("Ordered. Came in $450 over because of the soft-close drawers. Worth it.", "2026-07-18")])
    counters = k("Choose counters and backsplash", "Design", start="2026-07-10", due="2026-07-31", done="2026-07-30", estimate=240, created="2026-07-01",
                 values={budget: 5200, actual: 4980, vendor: "Stoneline Fabrication", materials: [MAT["Quartz"], MAT["Tile"]], approved: True, cost: 4980, paid: True})
    k("Quartz sample: pick between Cloud and Graphite", "Design", parent=counters, done="2026-07-22", due="2026-07-22", labels=[quick])
    k("Tile: order 5 extra boxes", "Design", parent=counters, done="2026-07-30", due="2026-07-30", labels=[quick, L["online"]])
    permit = k("Building permit", "Permits", start="2026-07-20", due="2026-08-21", done="2026-08-19", waits=[pick], priority="high", created="2026-07-10",
               values={budget: 650, actual: 640, cost: 640, paid: True, inspection: w.day(w.off("2026-09-28")), approved: True},
               notes="Filed by Rafael. Permit number BP-26-11873. The inspector wants the rough-in open before drywall.",
               comments=[("City says three to four weeks. Rafael filed it on the 20th.", "2026-07-21"), ("Approved! Pinned the card in the front window.", "2026-08-19")])
    k("Electrical permit", "Permits", start="2026-07-27", due="2026-08-21", done="2026-08-21", waits=[pick], created="2026-07-15", values={budget: 200, actual: 180, cost: 180, paid: True})
    pack = k("Pack up the kitchen", "Demolition", start="2026-08-29", due="2026-08-30", done="2026-08-30", labels=[weekend, L["with Sam"]], estimate=480,
             logged=[("2026-08-29", 300, "Boxes, so many boxes"), ("2026-08-30", 180, "")], created="2026-08-15",
             checklist=[("Pantry", True), ("Dishes and glasses", True), ("Pots and pans", True), ("Under the sink", True), ("Label every box", True)])
    temp = k("Set up the temporary kitchen in the garage", "Demolition", due="2026-08-30", done="2026-08-31", labels=[afternoon, L["with Sam"]], estimate=120,
             logged=[("2026-08-31", 150, "Microwave, kettle, folding table")], created="2026-08-15")
    demo = k("Demo: cabinets and the wall", "Demolition", start="2026-09-01", due="2026-09-09", done="2026-09-09", waits=[permit, pack], created="2026-08-20",
             values={contractor: HV, budget: 4200, actual: 4200},
             comments=[("Wall is gone. The room feels twice the size.\n\nFound a **2x10 header** already in the wall from some earlier job, so no beam needed. Saved about $1,200.", "2026-09-04")])
    plumbing = k("Plumbing rough-in", "Rough-in", start="2026-09-10", due="2026-09-18", done="2026-09-18", waits=[demo], created="2026-08-20",
                 values={contractor: HV, budget: 4600, actual: 4600, materials: [MAT["Fixtures"]]})
    electric = k("Electrical rough-in", "Rough-in", start="2026-09-14", due="2026-09-24", done="2026-09-25", waits=[demo], created="2026-08-20",
                 values={contractor: HV, budget: 5400, actual: 5950, materials: [MAT["Electrical"]]},
                 comments=[("Added two outlets on the island and a circuit for the induction range. That's the $550 over.", "2026-09-22")])
    rough = k("Rough-in inspection", "Rough-in", due="2026-09-28", time="09:00", done="2026-09-28", waits=[plumbing, electric], labels=[L["appointment"]],
              values={inspection: w.day(w.off("2026-09-28")), approved: True}, created="2026-09-10",
              comments=[("Passed. The inspector wanted one more nail plate by the sink.", "2026-09-28")])
    drywall = k("Drywall and patch the ceiling", "Rough-in", start="2026-09-29", due="2026-10-09", done="2026-10-09", waits=[rough], created="2026-09-10",
                values={contractor: HV, budget: 3800, actual: 3800})
    delivery = k("Cabinet delivery", "Cabinets", due="2026-10-12", done="2026-10-12", waits=[cabinets], created="2026-07-20", labels=[L["waiting"]],
                 values={vendor: "Northfield Cabinetry"}, changes=[(w.back("2026-10-01"), {"due_date": w.day(w.off("2026-10-12"))})],
                 comments=[("Northfield pushed delivery from **Oct 5 to Oct 12**. Drywall finishes the 9th anyway, so no harm done.", "2026-10-01")])
    install = k("Install cabinets", "Cabinets", start="2026-10-13", due="2026-10-23", done="2026-10-23", waits=[delivery, drywall], created="2026-09-20",
                values={contractor: HV, budget: 5200, actual: 5200, materials: [MAT["Wood"]]})
    k("Uppers", "Cabinets", parent=install, start="2026-10-13", due="2026-10-15", done="2026-10-15")
    k("Lowers and the island", "Cabinets", parent=install, start="2026-10-16", due="2026-10-21", done="2026-10-21")
    k("Crown molding and filler strips", "Cabinets", parent=install, start="2026-10-22", due="2026-10-23", done="2026-10-23")
    template = k("Counter template", "Counters", due="2026-10-26", done="2026-10-26", waits=[install], created="2026-10-01", values={vendor: "Stoneline Fabrication"})
    ctops = k("Counter install", "Counters", start="2026-11-09", due="2026-11-10", done="2026-11-10", waits=[template], created="2026-10-01",
              values={vendor: "Stoneline Fabrication", materials: [MAT["Quartz"]]},
              comments=[("Two weeks from template to install, as promised. The seam by the range is nearly invisible.", "2026-11-10")])
    tile = k("Backsplash tile", "Counters", start="2026-11-12", due="2026-11-20", done="2026-11-20", waits=[ctops], created="2026-10-15",
             values={contractor: HV, budget: 3400, actual: 3250, materials: [MAT["Tile"]]})
    paint = k("Paint the kitchen and dining room", "Finishes", start="2026-11-21", due="2026-11-29", done="2026-11-30", waits=[tile], created="2026-10-20",
              labels=[weekend, L["with Sam"]], estimate=720, values={budget: 400, actual: 362, materials: [MAT["Paint"]], cost: 362, paid: True},
              logged=[("2026-11-21", 240, "Prep and tape"), ("2026-11-22", 300, "First coat"), ("2026-11-28", 270, "Second coat"), ("2026-11-29", 120, "Touch-ups")],
              checklist=[("Patch and sand", True), ("Tape", True), ("Prime the new drywall", True), ("Two coats", True), ("Touch-ups", True)])
    backorder = k("Replace the backordered pendant lights", "Finishes", status="In progress", start="2026-11-24", due="2026-12-04", priority="high", created="2026-11-23",
                  labels=[L["online"]], values={budget: 450, actual: 486, vendor: "Lumen & Line", cost: 486, link: "https://example.com/lumen-line/order/55120"},
                  comments=[("The pendants we picked are backordered until **March**. Options:\n\n1. Wait (no)\n2. Same shape in brass, ships this week, $40 more\n3. Something else entirely\n\nGoing with 2.", "2026-11-24"),
                            ("Ordered the brass ones. Tracking says Thursday.", "2026-11-25")])
    pendants = k("Install the pendant lights", "Finishes", status="Waiting on contractor", due="2026-11-25", priority="high", waits=[backorder], created="2026-10-20",
                 labels=[L["waiting"]], values={contractor: HV, budget: 1200, materials: [MAT["Electrical"], MAT["Fixtures"]]},
                 comments=[("Late because of {t:Replace the backordered pendant lights}. Rafael's electrician can come the day after they arrive.", "2026-11-25")])
    shelves = k("Hang the open shelves", "Finishes", status="Scheduled", start="2026-12-05", due="2026-12-06", labels=[afternoon, L["with Sam"]], estimate=180,
                values={budget: 300, actual: 214, cost: 214, vendor: "Ridgeway Lumber"}, my_day=True, created="2026-11-01",
                checklist=[("Find the studs", False), ("Brackets level", False), ("Seal the boards", True)])
    final = k("Final inspection", "Finishes", status="Scheduled", due="2026-12-09", time="10:00", waits=[pendants], labels=[L["appointment"]], priority="high",
              values={inspection: w.day(w.off("2026-12-09"))}, created="2026-11-15", reminders=[w.remind_ahead("2026-12-09", "17:00", 1440)])
    punch = k("Punch list walkthrough with Rafael", "Finishes", status="Scheduled", due="2026-12-11", time="16:00", created="2026-11-20", estimate=60,
              values={contractor: HV, budget: 3600},
              checklist=[("Drawer by the fridge sticks", False), ("Caulk the backsplash edge", False), ("Paint scuff by the door", False), ("Missing cover plate on the island", False)],
              notes="Bring the list from {p:Renovation notes#Punch list}.")
    k("Final payment to Hollins & Vega", "Finishes", status="Scheduled", due="2026-12-14", waits=[final, punch], priority="high", labels=[L["bills"]], created="2026-06-29",
      values={contractor: HV, cost: 7850, paid: False, signed: EXPORTER})
    k("Donate the old cabinets", "Demolition", done="2026-09-12", due="2026-09-12", labels=[L["errand"]], created="2026-09-01",
      notes="The reuse center took all of them, even the corner one.")

    # Training.
    run = w.project("Half marathon", icon="lucide:dumbbell", color="green",
                    description="Riverside Half Marathon, Sunday October 18. Fourteen weeks of training from mid July. Goal: under 2:05. (Done: 2:04:37.)",
                    statuses=[("Planned", "todo"), ("Done", "done"), ("Skipped", "canceled")])
    kind, RUN = w.choices("Run type", ["Easy", "Tempo", "Intervals", "Long", "Race"], project=run)
    miles = w.field("Distance (mi)", "number", project=run)
    pace = w.field("Pace", "text", project=run)
    felt = w.field("Felt strong", "checkbox", project=run)
    longs = [("2026-07-19", 6, "10:40"), ("2026-07-26", 7, "10:35"), ("2026-08-02", 7, "10:30"), ("2026-08-09", 8, "10:28"), ("2026-08-16", 6, "10:10"),
             ("2026-08-23", 9, "10:25"), ("2026-08-30", 10, "10:22"), ("2026-09-06", 8, "10:05"), ("2026-09-13", 11, "10:18"), ("2026-09-20", 12, "10:15"),
             ("2026-09-27", 10, "10:02"), ("2026-10-04", 8, "9:55"), ("2026-10-11", 5, "9:40")]
    prev = None
    for i, (day, mi, p) in enumerate(longs):
        mins = int(mi * (int(p.split(":")[0]) + int(p.split(":")[1]) / 60))
        skipped = day == "2026-09-06"
        t = w.task(f"Long run: {mi} miles", project=run, status="Skipped" if skipped else "Done", due=day, done=day, time="07:00", created="2026-07-10",
                   values={kind: RUN["Long"], miles: mi, pace: p, felt: i % 3 != 1}, estimate=mins, key=f"Long run {i + 1}",
                   logged=[] if skipped else [(day, mins, f"{mi} mi at {p}")],
                   comments=[("Skipped: knee was sore after Thursday. Iced it and did 3 easy instead. See {t:Physical therapy for the knee}.", day)] if skipped else (),
                   waits=[prev] if prev else ())
        prev = t if not skipped else prev
    w.repeating("Tempo run", "FREQ=WEEKLY;BYDAY=TU", project=run, past_dues=["2026-07-21", "2026-07-28", "2026-08-04", "2026-08-11", "2026-08-18", "2026-08-25", "2026-09-01",
                                                                         "2026-09-08", "2026-09-15", "2026-09-22", "2026-09-29", "2026-10-06", "2026-10-13"],
                status="Skipped", done="2026-10-16", due="2026-10-20", values={kind: RUN["Tempo"], miles: 4}, estimate=40,
                notes="The series ended with the race. Kept for the history.")
    race = w.task("Race day: Riverside Half Marathon", project=run, status="Done", due="2026-10-18", time="07:30", done="2026-10-18", priority="high", waits=[prev],
                  values={kind: RUN["Race"], miles: 13.1, pace: "9:31", felt: True, link: "https://example.com/riverside-half/results/4471"},
                  estimate=125, logged=[("2026-10-18", 125, "2:04:37 chip time")], created="2026-07-10",
                  checklist=[("Bib and pins", True), ("Gels: 3", True), ("Watch charged", True), ("Throwaway sweatshirt", True)],
                  comments=[("**2:04:37.** Under the goal by 23 seconds!\n\n- Miles 1 to 8: right on 9:35\n- 9 to 11: hard, the bridge hill\n- Last mile: 9:02\n\nSam was at mile 10 with a sign.", "2026-10-18")])
    w.task("Sign up for the race", project=run, done="2026-07-08", due="2026-07-08", values={cost: 95, paid: True}, labels=[quick, L["online"]], created="2026-07-01")
    w.task("New running shoes", project=run, done="2026-07-15", due="2026-07-15", values={cost: 148, vendor: "Stride Running Co-op", paid: True}, labels=[L["errand"]], created="2026-07-02")
    w.task("Recovery week: walk, stretch, sleep", project=run, start="2026-10-19", due="2026-10-25", done="2026-10-25", waits=[race], created="2026-10-10")
    w.repeating("Easy run, 3 miles", "FREQ=WEEKLY;BYDAY=MO,TH,SA", project=run, past_dues=["2026-11-02", "2026-11-05", "2026-11-07", "2026-11-09", "2026-11-12", "2026-11-16", "2026-11-19", "2026-11-21", "2026-11-23", "2026-11-26", "2026-11-30"],
                status="Planned", due="2026-12-03", values={kind: RUN["Easy"], miles: 3}, estimate=33, my_day=True, labels=[quick],
                notes="Keeping a base over the winter: three easy runs a week, nothing longer than 5 miles until January.")
    w.task("Sign up for the Spring 10K", project=run, status="Planned", due="2027-01-10", values={cost: 55}, labels=[quick, L["online"]], created="2026-11-20",
           notes="Registration opens January 2. The early price lasts a week.")

    # Japan.
    japan = w.project("Japan, February 2027", icon="lucide:plane", color="red",
                      description="Two weeks with Sam: Tokyo, Hakone, Kyoto, Nara and Osaka. Fly out Saturday February 20, home Saturday March 6. Budget $9,500 for two.",
                      statuses=[("Ideas", "backlog"), ("To book", "todo"), ("Booked", "in-progress"), ("Done", "done"), ("Not doing", "canceled")])
    city, CITY = w.choices("City", ["Tokyo", "Hakone", "Kyoto", "Nara", "Osaka", "Hiroshima"], project=japan)
    conf = w.field("Confirmation", "text", project=japan)
    checkin = w.field("Check-in", "date", project=japan)
    who, WHO = w.choices("Who", ["Dana", "Sam"], multi=True, project=japan)
    both = [WHO["Dana"], WHO["Sam"]]

    def j(title, **kw):
        return w.task(title, project=japan, **kw)

    passports = j("Check passports are good through September 2027", done="2026-09-14", due="2026-09-15", labels=[quick], created="2026-09-01",
                  comments=[("Mine is fine. Sam's runs out in May 2027, so it has to be renewed first: {t:Renew Sam's passport}.", "2026-09-14")])
    renew = j("Renew Sam's passport", start="2026-09-15", due="2026-10-31", done="2026-10-22", waits=[passports], values={cost: 130, paid: True, who: [WHO["Sam"]]},
              created="2026-09-14", labels=[L["with Sam"], L["waiting"]], comments=[("It came! Five weeks, not the eight they warned about.", "2026-10-22")])
    j("Check the entry rules", done="2026-09-20", due="2026-09-30", labels=[quick, L["online"]], created="2026-09-14",
      notes="Visitors from the US need no visa for a stay this short. Fill in the arrival forms online about a week before: {t:Fill in the arrival forms online}.")
    flights = j("Book flights", status="Done", done="2026-11-03", due="2026-11-06", priority="high", waits=[renew], created="2026-09-20",
                values={cost: 2340, paid: True, conf: "KX7Q2M", vendor: "Pacific Crest Air", who: both, link: "https://example.com/pacificcrest/trips/KX7Q2M"},
                comments=[("Prices dropped $180 each on Tuesday. Booked:\n\n- **Out:** Sat Feb 20, 11:40, lands Sun 16:05\n- **Back:** Sat Mar 6, 17:30 from Osaka\n\nOpen-jaw, so no going back to Tokyo at the end.", "2026-11-03")],
                logged=[("2026-11-03", 50, "Comparing fares")])
    j("Choose seats", done="2026-11-04", due="2026-11-10", waits=[flights], labels=[quick], created="2026-11-03")
    j("Travel insurance", done="2026-11-10", due="2026-11-15", waits=[flights], values={cost: 186, paid: True, vendor: "Wayfarer Mutual"}, labels=[L["online"]], created="2026-11-03")
    rail = j("Decide: rail pass or single tickets", status="To book", due="2026-12-15", waits=[flights], priority="medium", estimate=60, created="2026-11-05",
             comments=[("Rough sums for two:\n\n| | Pass, 7 days | Single tickets |\n| --- | ---: | ---: |\n| Tokyo to Hakone to Kyoto | | $190 |\n| Kyoto to Nara and back | | $14 |\n| Kyoto to Hiroshima and back | | $210 |\n| Total | $660 | $414 |\n\nSingles win unless we add Hiroshima *and* another long trip.", "2026-11-28")])
    hotels = [("Tokyo: hotel in Asakusa, 4 nights", "Tokyo", "2027-02-21", "2027-02-25", "Booked", 960, "TK-55190"),
              ("Hakone: ryokan with an onsen, 1 night", "Hakone", "2027-02-25", "2027-02-26", "Booked", 540, "HK-2207"),
              ("Kyoto: guesthouse near Gion, 4 nights", "Kyoto", "2027-02-26", "2027-03-02", "To book", 880, None),
              ("Osaka: hotel by the river, 2 nights", "Osaka", "2027-03-02", "2027-03-04", "To book", 380, None)]
    stays = {}
    for title, c, day, out, st, price, ref in hotels:
        vals = {city: CITY[c], checkin: w.day(w.off(day)), cost: price, who: both}
        if ref:
            vals.update({conf: ref, paid: c == "Tokyo"})
        stays[c] = j(title, status=st, start=day, due=out, done=None, waits=[flights], values=vals, created="2026-11-03",
                     priority="high" if c == "Kyoto" else "none", reminders=[w.remind("2026-12-10", "17:00")] if st == "To book" else [],
                     comments=[("Kyoto fills up for the plum blossoms. Book this week.", "2026-11-30")] if c == "Kyoto" else ())
    j("Restaurant reservations in Kyoto", status="To book", due="2027-01-27", waits=[stays["Kyoto"]], values={city: CITY["Kyoto"]}, created="2026-11-10",
      checklist=[("Kaiseki dinner, one night", False), ("Tofu lunch near the temple", False), ("Izakaya with Sam's coworker's friend", False)],
      notes="Most places open bookings 30 days ahead, so January 27 for February 26.", reminders=[w.remind("2027-01-27", "16:00")])
    luggage = j("Send the big bags ahead from Tokyo to Kyoto", status="Ideas", due="2027-02-24", waits=[rail], values={city: CITY["Tokyo"], cost: 40}, created="2026-11-10",
                notes="So we can take the small bags to Hakone.")
    j("Fill in the arrival forms online", status="To book", due="2027-02-12", labels=[quick, L["online"]], created="2026-09-20", values={who: both})
    j("Pocket wifi or eSIM", status="To book", due="2027-02-01", labels=[quick, L["online"]], values={cost: 45}, created="2026-11-10")
    j("Get yen for the first days", status="To book", due="2027-02-16", labels=[L["errand"]], values={cost: 400}, created="2026-11-10")
    j("Cat sitter for Miso", status="To book", due="2027-01-15", labels=[L["waiting"]], created="2026-11-10",
      comments=[("Asked Priyanka next door. She'll know by mid January.", "2026-11-29")])
    pack_trip = j("Pack", status="To book", due="2027-02-19", labels=[afternoon], estimate=120, created="2026-11-10",
                  checklist=[("Passports", False), ("Printed hotel confirmations", False), ("Comfortable walking shoes", False), ("Rain jackets", False),
                             ("Adapter (same plugs, no adapter needed!)", True), ("Coin purse", False), ("Small towel", False), ("Meds", False)],
                  notes="The full list is on {p:Packing list}.")
    days = [("Tokyo: Asakusa and the river walk", "2027-02-22", "2027-02-22", "Tokyo"), ("Tokyo: museums in the park", "2027-02-23", "2027-02-23", "Tokyo"),
            ("Tokyo: day of food markets", "2027-02-24", "2027-02-24", "Tokyo"), ("Hakone: the loop by train, cable car and boat", "2027-02-25", "2027-02-26", "Hakone"),
            ("Kyoto: temples on the east side", "2027-02-27", "2027-02-27", "Kyoto"), ("Kyoto: bamboo grove and the river", "2027-02-28", "2027-02-28", "Kyoto"),
            ("Nara: deer park and the big hall", "2027-03-01", "2027-03-01", "Nara"), ("Osaka: castle park and street food", "2027-03-03", "2027-03-04", "Osaka")]
    prev = None
    for title, a, b, c in days:
        prev = j(title, status="Ideas", start=a, due=b, values={city: CITY[c], who: both}, waits=[stays[c]] if c in ("Kyoto", "Osaka") else [], created="2026-11-12")
    j("Hiroshima day trip", status="Ideas", start="2027-03-02", due="2027-03-02", values={city: CITY["Hiroshima"], cost: 210}, labels=[L["someday"]], waits=[rail], created="2026-11-12",
      notes="Only if we get single tickets cheap enough. See {t:Decide: rail pass or single tickets}.")
    j("Fly out", status="Booked", due="2027-02-20", time="11:40", waits=[pack_trip], values={conf: "KX7Q2M"}, created="2026-11-03", priority="high")
    j("Fly home from Osaka", status="Booked", due="2027-03-06", time="17:30", values={conf: "KX7Q2M", city: CITY["Osaka"]}, created="2026-11-03")
    j("Learn twenty useful phrases", status="To book", start="2026-12-01", due="2027-02-15", estimate=600, labels=[L["with Sam"]], created="2026-11-01",
      logged=[("2026-11-29", 25, "Greetings and thanks"), ("2026-12-01", 20, "Numbers")], notes="The list is on {p:Phrases}.")

    # Home and car.
    home = w.project("Home and car", icon="lucide:car", color="teal",
                     description="Everything that keeps the house and the car running. Mostly repeating jobs.",
                     statuses=[("To do", "todo"), ("Booked", "in-progress"), ("Done", "done")])
    mileage = w.field("Mileage", "number", project=home)
    w.repeating("Oil change and tire rotation", "FREQ=MONTHLY;INTERVAL=4", project=home, past_dues=["2026-06-13", "2026-10-03"], mode="completion",
                status="To do", due="2027-02-06", values={vendor: "Corner Garage", cost: 89, mileage: 48200}, labels=[L["errand"]], estimate=60,
                notes="Counted from when it's done. The car's at 46,900 now.")
    w.repeating("Replace the furnace filter", "FREQ=MONTHLY;INTERVAL=3;BYMONTHDAY=1", project=home, past_dues=["2026-07-01", "2026-10-01"],
                status="To do", due="2027-01-01", values={cost: 18}, labels=[quick], notes="16x25x1, MERV 11. Spares on the garage shelf.")
    w.repeating("Clean the gutters", "FREQ=MONTHLY;INTERVAL=6", project=home, past_dues=["2026-06-06"], status="To do", due="2026-12-05",
                labels=[weekend, L["with Sam"]], priority="medium", estimate=180, checklist=[("Borrow the tall ladder", True), ("Gloves and bucket", False), ("Flush the downspouts", False)])
    w.repeating("Test the smoke alarms", "FREQ=MONTHLY;INTERVAL=6", project=home, past_dues=["2026-06-14"], status="To do", due="2026-12-13", labels=[quick])
    w.task("Winter tires on", project=home, status="Booked", due="2026-12-08", time="08:00", values={vendor: "Corner Garage", cost: 60}, created="2026-11-20",
           reminders=[w.remind_ahead("2026-12-08", "16:00", 900)])
    w.task("Car registration", project=home, done="2026-08-12", due="2026-08-31", values={cost: 212, paid: True}, labels=[L["bills"], L["online"]], created="2026-08-01")
    w.task("Snow blower tune-up", project=home, done="2026-11-14", due="2026-11-15", values={cost: 75, vendor: "Corner Garage", paid: True}, labels=[L["errand"]], created="2026-11-01")
    w.task("Fix the sticky back door", project=home, done="2026-07-19", due="2026-07-20", labels=[quick], estimate=30, logged=[("2026-07-19", 20, "Planed the bottom edge")], created="2026-07-10")
    w.task("Replace the bathroom fan", project=home, status="To do", due="2027-01-23", labels=[afternoon], values={cost: 140}, created="2026-11-15", estimate=150)
    w.task("Water heater: flush it", project=home, status="To do", due="2027-01-16", repeat="FREQ=YEARLY", labels=[afternoon], created="2026-11-15")

    # Money and paperwork.
    money = w.project("Money and paperwork", icon="lucide:piggy-bank", color="lime",
                      description="Taxes, insurance, the budget and the bills that aren't on autopay.",
                      statuses=[("To do", "todo"), ("Waiting", "in-progress"), ("Done", "done")])
    account, ACCT = w.choices("Account", ["Checking", "Savings", "Credit card", "Brokerage"], project=money)
    m = lambda title, **kw: w.task(title, project=money, **kw)
    m("2025 taxes: file the return (extended)", done="2026-10-09", due="2026-10-15", priority="high", labels=[L["bills"]], estimate=240, created="2026-06-01",
      values={cost: 0, account: ACCT["Checking"]}, logged=[("2026-10-04", 150, "Forms in"), ("2026-10-09", 60, "Checked and filed")],
      comments=[("Filed. Refund of **$412**. The summary PDF is in Files, Money and paperwork, Taxes.", "2026-10-09")])
    m("Q3 estimated tax payment", done="2026-09-14", due="2026-09-15", values={cost: 1350, paid: True, account: ACCT["Checking"]}, labels=[L["bills"]], created="2026-09-01")
    m("Q4 estimated tax payment", status="To do", due="2027-01-15", values={cost: 1350, account: ACCT["Checking"]}, labels=[L["bills"]], created="2026-09-15",
      reminders=[w.remind_ahead("2027-01-15", "17:00", 4320)])
    m("Car insurance renewal", done="2026-07-27", due="2026-08-01", values={cost: 1104, paid: True, vendor: "Granite Shield Insurance", account: ACCT["Credit card"]}, created="2026-07-10")
    hi = m("Home insurance: compare quotes", status="Waiting", due="2026-12-18", priority="high", estimate=120, labels=[L["waiting"]], created="2026-11-16", waits=[final],
           values={vendor: "Granite Shield Insurance", cost: 1580}, my_day=True,
           logged=[("2026-11-18", 45, "Two quotes online"), ("2026-11-30", 30, "Called the broker")],
           comments=[("Renewal came in at **$1,580**, up from $1,320. The renovation raised the rebuild cost.\n\nQuotes so far are in the spreadsheet in Files. Still waiting on the broker for a third.", "2026-11-18"),
                     ("Broker says Friday. Things to ask:\n\n- [ ] Does the new kitchen need its own rider?\n- [x] Water backup coverage\n- [ ] Bundling with the car", "2026-11-30")])
    m("Property tax, second half", status="To do", due="2026-12-10", values={cost: 2215, account: ACCT["Checking"]}, labels=[L["bills"]], priority="high", my_day=True, created="2026-11-01")
    m("2027 budget", status="To do", start="2026-12-01", due="2026-12-31", estimate=180, created="2026-11-20", labels=[afternoon],
      notes="Start from {p:2027 budget}. The kitchen is paid off in December, so January frees up the savings line.")
    w.repeating("Monthly budget check-in", "FREQ=MONTHLY;BYMONTHDAY=28", project=money, past_dues=["2026-06-28", "2026-07-28", "2026-08-28", "2026-09-28", "2026-10-28", "2026-11-28"],
                status="To do", due="2026-12-28", estimate=45, labels=[quick], checklist=[("Categorize the card", False), ("Move savings", False), ("Note anything odd", False)])
    m("Gather 2026 tax documents", status="To do", due="2027-02-15", created="2026-11-20", checklist=[("W-2", False), ("1099s from the brokerage", False), ("Mortgage interest", False), ("Receipts for the home office", False)])
    m("Update the will", status="To do", labels=[L["someday"]], created="2026-06-10", notes="After the trip. Ask about naming a guardian for Miso. (Only half joking.)")
    m("Shred old statements", done="2026-08-23", labels=[quick], created="2026-08-01")

    # Health.
    health = w.project("Health", icon="lucide:heart", color="pink", description="Appointments, prescriptions and the knee.",
                       statuses=[("To book", "todo"), ("Booked", "in-progress"), ("Done", "done")])
    provider = w.field("Provider", "text", project=health)
    h = lambda title, **kw: w.task(title, project=health, **kw)
    h("Annual physical", done="2026-07-09", due="2026-07-09", time="08:30", labels=[L["appointment"]], values={provider: "Dr. Imelda Ruiz, Lakeview Clinic", cost: 0}, created="2026-06-01")
    w.repeating("Dentist cleaning", "FREQ=MONTHLY;INTERVAL=6", project=health, past_dues=["2026-06-18"], status="Booked", due="2026-12-17", time="10:30",
                labels=[L["appointment"]], values={provider: "Brookside Dental"}, reminders=[w.remind_ahead("2026-12-17", "18:30", 1440)])
    knee = h("Physical therapy for the knee", start="2026-09-08", due="2026-10-06", done="2026-10-06", values={provider: "Fieldstone Physical Therapy", cost: 160, paid: True},
             estimate=240, logged=[("2026-09-08", 50, "Assessment"), ("2026-09-15", 45, ""), ("2026-09-22", 45, ""), ("2026-09-29", 45, ""), ("2026-10-06", 40, "Cleared to race")],
             comments=[("Diagnosis: tight IT band, not the knee itself. Exercises:\n\n1. Clamshells, 3 x 15\n2. Foam roller, 2 minutes a side\n3. Single-leg bridges, 3 x 10", "2026-09-08")], created="2026-09-06")
    h("Flu shot", done="2026-10-02", due="2026-10-02", labels=[quick, L["errand"]], created="2026-09-20")
    h("Eye exam", status="To book", due="2027-01-08", labels=[L["appointment"]], values={provider: "Clearview Optometry"}, created="2026-11-20")
    h("Dermatologist: check the mole on my shoulder", status="Booked", due="2027-02-03", time="14:15", labels=[L["appointment"]], values={provider: "Dr. Ansel Kirby"},
      reminders=[w.remind_ahead("2027-02-03", "22:15", 1440)], created="2026-11-05")
    w.repeating("Refill the allergy prescription", "FREQ=MONTHLY;BYMONTHDAY=5", project=health, past_dues=["2026-09-05", "2026-10-05", "2026-11-05"], status="To book",
                due="2026-12-05", labels=[quick, L["errand"]], values={cost: 12})

    # Piano.
    piano = w.project("Piano", icon="lucide:music", color="purple",
                      description="Lessons with Ms. Albright on Thursdays. Winter recital January 23.",
                      statuses=[("Learning", "todo"), ("Practicing", "in-progress"), ("Polished", "done"), ("Shelved", "canceled")])
    level, LV = w.choices("Difficulty", ["Easy", "Medium", "Hard"], project=piano)
    minuet = w.task("Minuet in G", project=piano, status="Polished", done="2026-10-29", start="2026-08-20", due="2026-10-29", values={level: LV["Easy"]}, estimate=600, created="2026-08-20",
                    logged=[(d, 25, "") for d in ("2026-08-22", "2026-08-29", "2026-09-05", "2026-09-12", "2026-09-19", "2026-09-26", "2026-10-03", "2026-10-10", "2026-10-17", "2026-10-24")],
                    comments=[("Recorded a full take: it's in Files, Piano. The left hand in bar 12 is finally even.", "2026-11-18")])
    clair = w.task("Nocturne in E minor, first page", project=piano, status="Practicing", start="2026-11-05", due="2027-01-21", values={level: LV["Hard"]}, estimate=900, created="2026-11-05",
                   logged=[(d, 30, "") for d in ("2026-11-07", "2026-11-12", "2026-11-14", "2026-11-19", "2026-11-21", "2026-11-26", "2026-11-28", "2026-11-30")],
                   checklist=[("Bars 1 to 8, hands apart", True), ("Bars 1 to 8, together", True), ("Bars 9 to 16", False), ("Up to tempo", False)], my_day=True)
    recital = w.task("Winter recital", project=piano, status="Learning", due="2027-01-23", time="15:00", waits=[clair], priority="high", created="2026-11-05",
                     reminders=[w.remind_ahead("2027-01-23", "23:00", 2880)])
    w.repeating("Piano lesson", "FREQ=WEEKLY;BYDAY=TH", project=piano, past_dues=["2026-11-05", "2026-11-12", "2026-11-19", "2026-11-26"], status="Learning",
                due="2026-12-03", time="18:30", values={cost: 45}, estimate=45)
    w.task("Scales: all majors, two octaves", project=piano, status="Practicing", start="2026-10-01", due="2026-12-31", values={level: LV["Medium"]}, created="2026-09-01", estimate=300,
           logged=[("2026-11-20", 15, ""), ("2026-11-27", 15, "")])
    w.task("A waltz by ear", project=piano, status="Shelved", done="2026-09-30", due="2026-09-30", values={level: LV["Medium"]}, created="2026-08-01", notes="Not yet. Next year.")

    # The inbox.
    w.task("Call Grandma about the holidays", due=0, time="18:00", my_day=True, labels=[quick], created=1)
    w.task("Return the library books", due="2026-12-05", labels=[L["errand"]], created="2026-11-25")
    w.task("Cancel the streaming trial", due="2026-12-03", labels=[quick, L["online"], L["bills"]], created="2026-11-26", priority="medium")
    w.task("Holiday cards", due="2026-12-12", labels=[afternoon], created="2026-11-20",
           checklist=[("Buy cards", True), ("Addresses from last year", False), ("Stamps", False), ("Write them", False)])
    w.task("Idea: learn to make ramen before Japan", labels=[L["someday"]], created="2026-11-14")
    w.task("Look at standing desks", labels=[L["someday"], L["online"]], created="2026-10-02")

    # Views: a timeline, a table, a board and a list, and a report for the home page.
    t_view = w.view("My year", "timeline", filter={"showDone": True, "projects": [kitchen, japan, run, piano]},
                    display={"timeline": {"zoom": "month"}, "group": {"by": "project"}, "sort": [{"by": "start", "dir": "asc"}]})
    k_table = w.view("Kitchen budget", "table", project=kitchen, filter={"projects": [kitchen], "showDone": True},
                     display={"group": {"by": "field", "field": phase}, "sort": [{"by": "due", "dir": "asc"}],
                              "fields": {"table": {"show": ["label_group:Effort", "status", "due"], "hide": [vendor, link, quote, inspection, signed, paid, cost]}},
                              "table": {"order": ["status", "due", budget, actual, contractor, approved, materials, "label_group:Effort"],
                                        "widths": [{"col": "title", "px": 300}, {"col": budget, "px": 110}, {"col": actual, "px": 110}, {"col": contractor, "px": 190}],
                                        "summaries": [{"col": budget, "fn": "sum"}, {"col": actual, "fn": "sum"}, {"col": approved, "fn": "filled"}, {"col": "status", "fn": "bar"}, {"col": "due", "fn": "range"}]}})
    j_board = w.view("Japan by city", "board", project=japan, filter={"projects": [japan], "showDone": True},
                     display={"columns": {"by": "field", "field": city}, "sort": [{"by": "start", "dir": "asc"}, {"by": "due", "dir": "asc"}],
                              "fields": {"board": {"show": [cost, checkin, "status", "due"]}}})
    week = w.view("This week", "list", filter={"due": "week"},
                  display={"group": {"by": "project"}, "sort": [{"by": "due", "dir": "asc"}, {"by": "priority", "dir": "desc"}],
                           "fields": {"list": {"show": ["due", "labels", "checklist", "reminders"]}}})
    report = w.view("How the year went", "report", filter={"showDone": True},
                    display={"report": {"tab": "flow", "period": "months3", "from": None, "to": None, "project": None}})

    # Automations: they come in switched off; Settings, Automations turns each on.
    waiting_status = w.project_statuses[kitchen]["Waiting on contractor"]
    w.automation("Waiting on the contractor gets the waiting label",
                 {"when": {"on": "status", "value": waiting_status}, "then": [{"do": "add_label", "value": L["waiting"]}]}, project=kitchen)
    w.automation("Done means no longer waiting",
                 {"when": {"on": "completed"}, "config": {"filter": {"labels": [L["waiting"]]}}, "then": [{"do": "remove_label", "value": L["waiting"]}]})
    w.automation("Bills due in three days go to the top",
                 {"when": {"on": "due", "value": "3"}, "config": {"filter": {"labels": [L["bills"]]}},
                  "then": [{"do": "priority", "value": "high"}, {"do": "comment", "value": "Due in three days. Pay it or put it on autopay."}]})
    w.automation("New errands get a date and a size",
                 {"when": {"on": "label", "value": L["errand"]}, "then": [{"do": "due", "value": "+3"}, {"do": "add_label", "value": quick}]})

    # Templates.
    tid, s_idea, s_book, s_booked, s_done = (w.id() for _ in range(5))
    f_city, f_cost = w.id(), w.id()
    t_book, t_stay, t_ins, t_pack, t_go = (w.id() for _ in range(5))
    main_id, packing = w.id(), w.id()
    w.template("project", "Trip", dict(v=1, project=dict(
        id=tid, name="Trip", description="A trip from first idea to unpacking. Rename it, set the dates, and move the tasks to match.", icon="lucide:plane", color="red",
        statuses=[dict(id=s_idea, name="Ideas", category="backlog"), dict(id=s_book, name="To book", category="todo"),
                  dict(id=s_booked, name="Booked", category="in-progress"), dict(id=s_done, name="Done", category="done")],
        fields=[dict(id=f_city, name="City", type="text", options=[]), dict(id=f_cost, name="Cost", type="number", options=[])],
        views=[dict(name="Plan", type="timeline", filter={"projects": [tid]}, display={"timeline": {"zoom": "week"}}),
               dict(name="By status", type="board", filter={"projects": [tid], "showDone": True}, display={"fields": {"board": {"show": [f_city, f_cost, "due"]}}})],
        pages=[dict(id=main_id, parent=None, title="", body="## Where and when\n\n## Budget\n\n| Item | Cost |\n| --- | ---: |\n| Flights | |\n| Stays | |\n| Food | |\n"),
               dict(id=packing, parent=main_id, title="Packing list", body="- [ ] Passports or ID\n- [ ] Chargers\n- [ ] Medicine\n- [ ] Rain jacket\n")],
        automations=[dict(name="Booked things are paid for", rule={"when": {"on": "status", "value": s_booked}, "then": [{"do": "comment", "value": "Booked. Add the confirmation number and the cost."}]})]),
        tasks=[sd.tpl_task(t_book, "Book flights", status=s_book, category="todo", start=0, due=7, estimate=60, values={f_cost: 0}),
               sd.tpl_task(t_stay, "Book places to stay", status=s_book, category="todo", start=3, due=14, waits=[t_book], estimate=90),
               sd.tpl_task(t_ins, "Travel insurance", status=s_book, category="todo", due=14, waits=[t_book], estimate=20),
               sd.tpl_task(t_pack, "Pack", status=s_idea, category="backlog", due=40, waits=[t_stay], checklist=["Documents", "Chargers", "Medicine", "Snacks"]),
               sd.tpl_task(t_go, "Leave", status=s_idea, category="backlog", due=41, waits=[t_pack], priority="high")]), days=30)
    w.template("task", "Doctor's appointment", dict(v=1, tasks=[sd.tpl_task(w.id(), "Doctor's appointment", category="todo", due=14, estimate=90,
               labels=[tpl_label(w, L, "appointment", "cyan")],
               checklist=["Insurance card", "List of questions", "Current medications", "Book the follow-up before leaving"],
               notes="Write the questions down first. Ask for a printout of anything they change.")]), days=60)
    q, q1, q2, q3 = w.id(), w.id(), w.id(), w.id()
    w.template("task", "Home repair with quotes", dict(v=1, tasks=[
        sd.tpl_task(q, "Home repair", category="todo", due=30, estimate=240, labels=[tpl_label(w, L, "Effort: A weekend", "red")], values={cost: 0},
                    notes="What's wrong, where, and since when."),
        sd.tpl_task(q1, "Get three quotes", parent=q, category="todo", due=10, checklist=["First quote", "Second quote", "Third quote"]),
        sd.tpl_task(q2, "Pick one and book it", parent=q, category="todo", due=14, waits=[q1]),
        sd.tpl_task(q3, "Pay and file the receipt", parent=q, category="todo", due=30, waits=[q2], labels=[tpl_label(w, L, "bills", "lime")])]), days=90)
    review = w.id()
    w.template("page", "Monthly review", dict(v=1, tasks=[], pages=[
        dict(id=review, parent=None, title="Review, {{today}}", body="## What went well\n\n- \n\n## What didn't\n\n- \n\n## Money\n\n| | Planned | Spent |\n| --- | ---: | ---: |\n| Groceries | | |\n| House | | |\n| Fun | | |\n\n## Next month\n\n- [ ] \n")]), days=40)

    # The workspace's wiki.
    top = w.main_page(name="Dana's notebook", body="")
    recipes = w.page("Recipes", top, body="Things we actually cook. Weeknights first.\n\n- {p:Miso salmon with greens}\n- {p:Sam's chili}\n\n> [!TIP]\n> Double the chili and freeze half. Future you says thanks.")
    w.page("Miso salmon with greens", recipes, body="""<!-- mila:page font=source-serif -->

**Serves 2. Twenty-five minutes.**

<!-- mila:columns 1:2 -->

### You need

- 2 salmon fillets
- 2 tbsp white miso
- 1 tbsp honey
- 1 tbsp rice vinegar
- 1 bunch of greens (chard or bok choy)
- Rice, to serve

<!-- mila:column -->

### Method

1. Heat the oven to **425 F**.
2. Whisk the miso, honey and vinegar. Spread it on the salmon.
3. Roast for 12 minutes, until it flakes.
4. Wilt the greens in a pan with a splash of water and a pinch of salt.
5. Serve over rice with the pan juices.

<!-- mila:end -->

<details>
<summary>Variations we liked</summary>

- Swap the honey for maple syrup.
- Add a teaspoon of chili crisp to the glaze.
- Tofu instead of salmon: press it first, roast 20 minutes.

</details>

> Practice for Japan: {t:Idea: learn to make ramen before Japan}.
""")
    w.page("Sam's chili", recipes, body="""**Serves 6. About two hours, mostly waiting.**

| Ingredient | Amount | Note |
| --- | ---: | --- |
| Ground beef | 2 lb | or 1 lb beef, 1 lb chorizo |
| Onions | 2 | diced |
| Kidney beans | 2 cans | drained |
| Crushed tomatoes | 28 oz | |
| Chili powder | 3 tbsp | <mark data-color="yellow">the secret is to toast it first</mark> |
| Cocoa powder | 1 tsp | yes, really |

1. Brown the meat in batches. Don't crowd the pot.
2. Soften the onions in the fat, then toast the spices for one minute.
3. Everything in, simmer **90 minutes** with the lid off for the last half hour.

- [x] Make for the game on Sunday
- [ ] Try it with smoked paprika
""")
    reading = w.page("Reading list", top, body="""Books for the year. ~~Twelve~~ Ten is plenty.

| Title | Author | Status | Rating |
| --- | --- | --- | ---: |
| The Salt Road | Wren Halloway | Finished in July | 4 |
| Night Ferry to Lisbon | Tomas Ekdahl | Finished in August | 5 |
| A Field Guide to Small Repairs | June Marrow | Finished in September | 3 |
| The Long Way Round the Lake | Oriana Pace | Reading | |
| Pillow Book for a Modern Traveler | Kenji Moriyama | For the plane | |

## Up next

- [ ] *The Cartographer's Daughter*
- [ ] *Winter Light, Summer Rain* (for Japan)
- [x] ~~*Everything Is Fine*~~ gave up after fifty pages

> "A reader lives a thousand lives before he dies." Old saying, still true.
""")
    # Kitchen wiki.
    kmain = w.main_page(kitchen, name="Kitchen renovation wiki", body="")
    knotes = w.page("Renovation notes", kmain, project=kitchen, body="")
    # Japan wiki.
    jmain = w.main_page(japan, name="Japan wiki", body="")
    w.page("Packing list", jmain, project=japan, body="""Pack light: we carry everything up stairs in old Kyoto.

<!-- mila:columns 1:1:1 -->

**Clothes**

- [ ] 5 tops
- [ ] 2 pants
- [ ] Rain jacket
- [ ] Slip-on shoes (lots of shoes off)

<!-- mila:column -->

**Documents**

- [ ] Passports
- [ ] Hotel confirmations, printed
- [ ] Insurance card
- [x] Copies in the cloud

<!-- mila:column -->

**Small things**

- [ ] Coin purse
- [ ] Small towel
- [ ] Folding bag for shopping
- [ ] Meds

<!-- mila:end -->

Task: {t:Pack}.
""")
    w.page("Phrases", jmain, project=japan, body="""| English | Japanese | Say it |
| --- | --- | --- |
| Thank you | ありがとうございます | a-ri-ga-tou go-zai-mas |
| Excuse me | すみません | su-mi-ma-sen |
| How much is it? | いくらですか | i-ku-ra des-ka |
| Where is the station? | 駅はどこですか | e-ki wa do-ko des-ka |
| Delicious! | おいしい | o-i-shii |

> [!NOTE]
> *Sumimasen* does most of the work: excuse me, sorry, and thank you for the trouble.

Practice: {t:Learn twenty useful phrases}.
""")
    # Training wiki.
    rmain = w.main_page(run, name="Half marathon wiki", body="")
    # Money wiki.
    mmain = w.main_page(money, name="Money wiki", body="Where the money goes. The plan for next year is {p:2027 budget}.")
    w.page("2027 budget", mmain, project=money, body="""Take-home is about **$7,900 a month** for the two of us.

| Category | Monthly | Yearly | Note |
| --- | ---: | ---: | --- |
| Mortgage | 2,150 | 25,800 | |
| Groceries | 900 | 10,800 | |
| Utilities | 310 | 3,720 | higher in winter |
| Insurance | 245 | 2,940 | <mark data-color="pink">home went up</mark> |
| Car | 280 | 3,360 | |
| Savings | 1,500 | 18,000 | back up from $600 once the kitchen is paid |
| Fun and travel | 600 | 7,200 | Japan comes from savings |
| Everything else | 1,915 | 22,980 | |
| **Total** | **7,900** | **94,800** | |

The workbook with the details is in Files, *Budget 2027.xlsx*.

<details>
<summary>How we split things</summary>

Shared costs come out of the joint account. Each of us puts in the same share of take-home, and keeps the rest.

</details>
""")
    # Pictures and the pages that show them.
    tokyo_img = w.picture(jmain, "tokyo.png", sp.tokyo().png(), 75, "center", "Tokyo at dusk, from the river")
    hakone_img = w.picture(jmain, "hakone.webp", sp.hakone().webp(), 50, "right", "Hakone: the lake, and the mountain on a clear day")
    kyoto_img = w.picture(jmain, "kyoto.png", sp.kyoto().png(), 50, "left", "Kyoto in late winter")
    osaka_img = w.picture(jmain, "osaka.png", sp.osaka().png(), 75, "center", "Osaka: the canal at night")
    w.set_body(jmain, f"""Two weeks, five cities, one carry-on each. **Out February 20, home March 6.**

<!-- mila:view {j_board} -->
{w.ref(j_board, "Japan by city")}

## Tokyo, February 21 to 25

{tokyo_img}

| Day | Plan | Booked |
| --- | --- | --- |
| Sun 21 | Land 16:05, train to Asakusa, early night | Hotel: TK-55190 |
| Mon 22 | {{t:Tokyo: Asakusa and the river walk}} | |
| Tue 23 | {{t:Tokyo: museums in the park}} | |
| Wed 24 | {{t:Tokyo: day of food markets}} | Send bags ahead |

## Hakone, February 25

{hakone_img}

The loop: train up the mountain, cable car over the volcanic valley, boat across the lake. One night in a ryokan with dinner and breakfast (*HK-2207*). If it's clear, the mountain shows from the boat.

## Kyoto, February 26 to March 2

{kyoto_img}

- <mark data-color="yellow">Still to book</mark>: {{t:Kyoto: guesthouse near Gion, 4 nights}}
- {{t:Kyoto: temples on the east side}}: start early, the main gate opens at 6:00
- {{t:Kyoto: bamboo grove and the river}}
- Day trip: {{t:Nara: deer park and the big hall}}

## Osaka, March 2 to 6

{osaka_img}

1. Castle park in the morning
2. Street food along the canal at night
3. Fly home Saturday afternoon

<details>
<summary>Budget for two</summary>

| | Planned | Booked |
| --- | ---: | ---: |
| Flights | 2,400 | 2,340 |
| Stays | 2,900 | 1,500 |
| Trains | 600 | |
| Food | 2,100 | |
| Everything else | 1,500 | 186 |
| **Total** | **9,500** | **4,026** |

</details>

See also {{p:Packing list}} and {{p:Phrases}}.
""")
    before = w.picture(knotes, "kitchen-before.jpg", sp.media("kitchen-before.jpg"), 100, "center", "Before: June")
    after = w.picture(knotes, "kitchen-after.jpg", sp.media("kitchen-after.jpg"), 100, "center", "After: last week, waiting on the pendants")
    w.set_body(knotes, f"""<!-- mila:columns -->

{before}

<!-- mila:column -->

{after}

<!-- mila:end -->

## Where it stands

Everything but the lights. {{t:Install the pendant lights}} waits on {{t:Replace the backordered pendant lights}}, and the {{t:Final inspection}} waits on both.

<!-- mila:view {k_table} table -->
{w.ref(k_table, "Kitchen budget")}

## Quotes

| Contractor | Quote | Start | Notes |
| --- | ---: | --- | --- |
| **Hollins & Vega Builders** | $31,400 | Sept 1 | Detailed schedule, references checked |
| Brightline Remodeling | $36,900 | Oct 15 | Nice work, slow to answer |
| Oak & Iron Home | $28,700 | "Spring" | No date, no deal |

## The plan, as it went

```mermaid
gantt
  dateFormat YYYY-MM-DD
  title Kitchen, June to December
  section Design
  Quotes and choices :done, 2026-06-08, 2026-07-31
  section Permits
  Building permit :done, 2026-07-20, 2026-08-19
  section Build
  Demolition :done, 2026-09-01, 2026-09-09
  Rough-in :done, 2026-09-10, 2026-09-28
  Cabinets :done, 2026-10-13, 2026-10-23
  Counters and tile :done, 2026-11-09, 2026-11-20
  section Finish
  Paint :done, 2026-11-21, 2026-11-30
  Lights and inspection :active, 2026-11-24, 2026-12-09
```

## Budget

| Line | Budget | Spent so far |
| --- | ---: | ---: |
| Contractor | 31,400 | 27,000 |
| Cabinets | 12,400 | 12,850 |
| Counters | 5,200 | 4,980 |
| Lights | 450 | 486 |
| Paint and shelves | 700 | 576 |
| Permits | 850 | 820 |
| **Total** | **51,000** | **46,712** |

==About $500 over== when the last bills are in, almost all of it the extra outlets and the drawers. The live numbers are in the table above.

## Punch list

- [ ] Drawer by the fridge sticks
- [ ] Caulk the backsplash edge
- [ ] Paint scuff by the door
- [ ] Missing cover plate on the island
- [x] Hinge on the corner upper

<details>
<summary>Things we'd do differently</summary>

1. Order the lights **with** the cabinets. Eight weeks is normal for anything nice.
2. Ask for the header check before pricing a beam.
3. Set up the garage kitchen a week earlier: we lived on takeout for five days.

</details>
""".replace("==About $500 over==", "<mark data-color=\"green\">About $500 over</mark>"))
    w.version(knotes, "## Where it stands\n\nDemolition starts September 1.\n\n## Quotes\n\nHollins & Vega $31,400, Brightline $36,900, Oak & Iron $28,700.", w.back("2026-08-25"))
    w.version(knotes, "## Where it stands\n\nCabinets are in. Counters template on the 26th.\n\n## Quotes\n\n| Contractor | Quote |\n| --- | ---: |\n| Hollins & Vega | $31,400 |\n| Brightline | $36,900 |\n| Oak & Iron | $28,700 |", w.back("2026-10-24"))
    w.page_thread(knotes, "Order the lights", [("Write this on every renovation forum I can find.", w.back("2026-11-25"), None)])
    w.set_body(kmain, """Everything about the kitchen: the {p:Renovation notes}, the plans in the Files tab, and the contractor's contract with all three versions.

> [!IMPORTANT]
> Rafael's cell is in his contact card, not here. Office hours are 7:00 to 15:30.
""")
    route = w.picture(rmain, "route.png", sp.route_map().png(), 75, "center", "The race route: along the river, over the bridge at mile 9")
    w.set_body(rmain, f"""Fourteen weeks to the {{t:Race day: Riverside Half Marathon}}.

{route}

## Training paces

| Run | Pace | Each week |
| --- | --- | --- |
| Easy | 10:30 to 11:00 | 2 |
| Tempo | 9:15 | 1 |
| Long | 10:15 to 10:40 | 1 |

## Race day plan

1. Up at 5:00, oatmeal and coffee by 5:30.
2. Start slow: miles 1 to 3 at **9:45**.
3. Gel at miles 4, 8 and 11.
4. The bridge hill at mile 9 is the hard part. Shorter steps.

```python
# Pace from a finish time, for the goal sheet
def pace(h, m, s, miles=13.1):
    per_mile = (h * 3600 + m * 60 + s) / miles
    return f"{{int(per_mile // 60)}}:{{int(per_mile % 60):02d}}"

print(pace(2, 4, 37))  # 9:31
```
""")
    w.set_body(top, f"""<!-- mila:page font=nunito -->

Hi. This is where the house, the money, the trip and everything else live.

<!-- mila:columns 1:1 -->

### This month

- Finish the kitchen: {{t:Final inspection}} on the 9th
- {{t:Home insurance: compare quotes}}
- {{t:Property tax, second half}}
- Book {{t:Kyoto: guesthouse near Gion, 4 nights}}

<!-- mila:column -->

### Coming up

- {{t:Winter recital}}, January 23
- Japan: February 20 to March 6
- {{t:Q4 estimated tax payment}}

<!-- mila:end -->

## This week

<!-- mila:view {week} -->
{w.ref(week, "This week")}

## The year so far

<!-- mila:report {report} made-done -->
{w.ref(report, "How the year went")}

## Pages

| Page | What's there |
| --- | --- |
| {{p:Renovation notes}} | Photos, quotes, the budget |
| {{p:Japan wiki}} | The itinerary, city by city |
| {{p:Recipes}} | Weeknight dinners |
| {{p:Reading list}} | Ten books for the year |
| {{p:2027 budget}} | Next year's plan |
""", )
    w.page_thread(top, "Finish the kitchen", [("Remember to photograph everything before the shelves go up.", w.back("2026-12-01"), None)], resolved_days=None)

    # Files.
    docs = w.folder("Documents", days=w.back("2026-06-02"))
    photos = w.folder("Photos", days=w.back("2026-06-02"))
    code = w.folder("Scripts", days=w.back("2026-07-01"))
    w.stored_file("Home insurance quotes 2027.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
                  [(insurance_xlsx(), w.back("2026-11-30"), None)], folder=docs)
    letter = w.stored_file("Letter to the neighbors about the noise.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
                           [(neighbor_letter(), w.back("2026-08-27"), None)], folder=docs)
    w.stored_file("Wi-Fi and house notes.txt", "text/plain", [(HOUSE_NOTES.encode(), w.back("2026-06-15"), None)], folder=docs)
    w.stored_file("Grocery staples.md", "text/markdown", [(GROCERIES.encode(), w.back("2026-09-01"), None),
                                                          (GROCERIES.replace("- [ ] Miso", "- [x] Miso").encode(), w.back("2026-11-20"), None)], folder=docs)
    w.stored_file("Hakone postcard.webp", "image/webp", [(sp.hakone(480, 280).webp(), w.back("2026-11-12"), None)], folder=photos)
    w.stored_file("Kitchen after.jpg", "image/jpeg", [(sp.media("kitchen-after.jpg"), w.back("2026-11-30"), None)], folder=photos)
    w.stored_file("budget.py", "text/x-python", [(BUDGET_PY.encode(), w.back("2026-07-05"), None)], folder=code)
    w.stored_file("rename-photos.go", "text/x-go", [(RENAME_GO.encode(), w.back("2026-08-02"), None)], folder=code)
    w.stored_file("pace.js", "text/javascript", [(PACE_JS.encode(), w.back("2026-07-20"), None)], folder=code)
    w.stored_file("trip.yaml", "application/yaml", [(TRIP_YAML.encode(), w.back("2026-11-12"), None)], folder=code)
    # The kitchen's files.
    plans = w.folder("Plans", project=kitchen, days=w.back("2026-06-08"))
    receipts = w.folder("Receipts", project=kitchen, days=w.back("2026-07-18"))
    layout = w.stored_file("Kitchen layout.svg", "image/svg+xml", [(kitchen_plan_svg(), w.back("2026-06-08"), None)], project=kitchen, folder=plans)
    contract = w.stored_file("Contract, Hollins & Vega.pdf", "application/pdf", [
        (contract_pdf(1), w.back("2026-06-26"), None), (contract_pdf(2), w.back("2026-06-28"), None), (contract_pdf(3), w.back("2026-06-29"), None)],
        project=kitchen)
    w.stored_file("Kitchen before.jpg", "image/jpeg", [(sp.media("kitchen-before.jpg"), w.back("2026-06-06"), None)], project=kitchen, folder=plans)
    w.stored_file("Cabinet order.csv", "text/csv", [(CABINET_CSV.encode(), w.back("2026-07-18"), None)], project=kitchen, folder=receipts)
    w.stored_file("Permit BP-26-11873.pdf", "application/pdf", [(permit_pdf(), w.back("2026-08-19"), None)], project=kitchen, folder=receipts)
    w.link_file(contract, task=pick)
    w.link_file(layout, task=measure)
    w.link_file(contract, page=knotes)
    w.link_file(letter, task=demo)
    # Training, Japan, piano and money.
    w.stored_file("Run log.csv", "text/csv", [(run_log_csv(longs), w.back("2026-10-18"), None)], project=run)
    w.stored_file("Race route.png", "image/png", [(sp.route_map().png(), w.back("2026-10-12"), None)], project=run)
    w.stored_file("Mileage by week.svg", "image/svg+xml", [(sp.svg_bars("Long run, miles a week", [d[5:].replace("-", "/") for d, _, _ in longs] + ["10/18"],
                                                                         [("Long run", [m for _, m, _ in longs] + [13.1], "#3c8d5a")]), w.back("2026-10-19"), None)], project=run)
    video = w.stored_file("Race route flyover.mp4", "video/mp4", [(sp.media("route.mp4"), w.back("2026-10-12"), None)], project=run)
    w.link_file(video, task=race)
    deck = w.stored_file("Japan plan for the family.pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation",
                         [(japan_deck(), w.back("2026-11-26"), None)], project=japan)
    w.link_file(deck, page=jmain)
    w.stored_file("Itinerary.pdf", "application/pdf", [(itinerary_pdf(), w.back("2026-11-28"), None)], project=japan)
    take = w.stored_file("Minuet in G, practice take.ogg", "audio/ogg", [(sp.media("minuet.ogg"), w.back("2026-11-18"), None)], project=piano)
    w.link_file(take, task=minuet)
    taxes = w.folder("Taxes", project=money, days=w.back("2026-06-01"))
    w.stored_file("2025 return summary.pdf", "application/pdf", [(tax_pdf(), w.back("2026-10-09"), None)], project=money, folder=taxes)
    budget_file = w.stored_file("Budget 2027.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", [(budget_xlsx(), w.back("2026-12-01"), None)], project=money)
    w.link_file(budget_file, page=w.page_names["2027 budget"])
    w.link_file(budget_file, task=w.task_names["2027 budget"])
    return w


# A bicycle shop opening a second store.

STAFF = [("Maya Lindqvist", "owner", "Owner"), ("Theo Barrett", "admin", "General manager, Millbrook"),
         ("Priya Raman", "member", "Store manager, Eastgate"), ("Marcus Odell", "member", "Head mechanic"),
         ("Lena Fischer", "member", "Mechanic"), ("Sam Whitaker", "member", "Mechanic"), ("Jasmine Cole", "member", "Marketing"),
         ("Harold Nguyen", "member", "Bookkeeper"), ("Felix Moreno", "member", "Web developer"), ("Ava Brooks", "member", "Sales lead"),
         ("Diego Santos", "member", "Sales"), ("Ruth Kowalski", "member", "Buyer"), ("Owen Park", "member", "Seasonal mechanic"),
         ("Nora Ellison", "admin", "Operations and people")]


def business(sd, today: dt.date, now: dt.datetime, rng) -> object:
    """Bramblewood Cycles: a bike shop and workshop in Millbrook opening a second store in Eastgate."""
    Demo = demo_class(sd)
    w = Demo("Bramblewood Cycles", "business-demo", today, now, rng, [(n, r) for n, r, _ in STAFF])
    EXPORTER = sd.EXPORTER

    L = labels(w, [
        ("Area: Front of house", "blue"), ("Area: Workshop", "orange"), ("Area: Online", "cyan"), ("Area: Office", "purple"),
        ("blocked", "red"), ("customer waiting", "amber"), ("vendor", "teal"), ("needs approval", "pink"),
        ("warranty", "indigo"), ("safety", "yellow")])
    AREA = {"front": L["Area: Front of house"], "shop": L["Area: Workshop"], "online": L["Area: Online"], "office": L["Area: Office"]}

    # Fields every project has. Lead names who runs a task, since only the
    # person importing comes in as an account.
    lead, LEAD = w.choices("Lead", [n for n, _, _ in STAFF])
    location, LOC = w.choices("Location", ["Millbrook", "Eastgate", "Online", "Both stores"])
    cost = w.field("Cost", "number")
    vendor = w.field("Vendor", "text")
    approved = w.field("Approved", "checkbox")
    approver = w.field("Approver", "user")
    link = w.field("Link", "url")
    full = {n.split()[0]: n for n, _, _ in STAFF}

    def task(title, project, who=None, area=None, loc=None, labels=(), values=None, **kw):
        vals = dict(values or {})
        if who:
            vals[lead] = LEAD[full[who]]
            kw.setdefault("assigned", who == "Maya")
        if loc:
            vals[location] = LOC[loc]
        tags = list(labels) + ([AREA[area]] if area else [])
        return w.task(title, project=project, labels=tags, values=vals, **kw)

    # The second store.
    eg = w.project("Eastgate opening", icon="lucide:flag", color="green",
                   description="Our second store: 4,200 square feet at 1180 Eastgate Avenue, with a full workshop. Lease signed October 2, "
                               "soft open February 20, grand opening weekend March 6 and 7. Budget $350,000. Theo runs the project; Priya runs the store.",
                   statuses=[("Not started", "backlog"), ("Ready", "todo"), ("In progress", "in-progress"), ("Blocked", "in-progress"),
                             ("Done", "done"), ("Dropped", "canceled")])
    phase, PH = w.choices("Phase", ["Lease", "Permits", "Build-out", "Fixtures", "Hiring", "Inventory", "Launch"], project=eg)
    budget = w.field("Budget", "number", project=eg)
    actual = w.field("Actual", "number", project=eg)
    contractor = w.field("Contractor", "text", project=eg)
    quote = w.field("Quote", "url", project=eg)
    inspection = w.field("Inspection", "date", project=eg)
    trades, TR = w.choices("Trades", ["Electrical", "Plumbing", "Carpentry", "Paint", "Flooring", "Signage", "IT"], multi=True, project=eg)
    IB = "Ironbridge Construction"

    def e(title, ph, who, **kw):
        vals = kw.pop("values", {})
        vals[phase] = PH[ph]
        return task(title, eg, who, loc="Eastgate", values=vals, **kw)

    sites = e("Shortlist three sites", "Lease", "Theo", start="2026-09-01", due="2026-09-11", done="2026-09-10", area="office", estimate=600, created="2026-08-20",
              logged=[("2026-09-02", 180, "Tours with the broker", "Theo"), ("2026-09-04", 120, "Foot traffic counts", "Diego"), ("2026-09-09", 90, "Site comparison", "Theo")],
              comments=[("Three that work:\n\n| Site | Sq ft | Rent | Parking |\n| --- | ---: | ---: | --- |\n| 1180 Eastgate Ave | 4,200 | $6,900 | Shared lot |\n| Mill Pond Plaza | 3,600 | $7,400 | Plenty |\n| 22 Foundry Row | 5,000 | $8,100 | Street |\n\n{@:Maya} Eastgate has the roll-up door for the workshop. My vote.", "2026-09-10", "Theo")])
    lease = e("Negotiate the Eastgate lease", "Lease", "Maya", start="2026-09-08", due="2026-09-30", done="2026-09-29", waits=[sites], area="office", estimate=900,
              values={vendor: "Eastgate Commons LLC", approver: EXPORTER, approved: True}, created="2026-09-08",
              logged=[("2026-09-15", 120, "Redlines with the lawyer"), ("2026-09-22", 90, "Call with the landlord"), ("2026-09-28", 60, "Final read", "Nora")],
              comments=[("Landlord's first draft is in Files, Eastgate opening, Lease. Asks:\n\n1. Five years, not ten\n2. Four months free rent for the build-out\n3. **Landlord replaces the rooftop unit** before we start\n\n{@:Nora} can you check the insurance clauses?", "2026-09-15"),
                        ("Insurance clauses are fine once our umbrella policy names them. Version 2 has my notes.", "2026-09-18", "Nora"),
                        ("Version 3 is the one: five years, three months free, and they replace the HVAC. Signing Friday.", "2026-09-29", "Theo")])
    signed = e("Sign the lease", "Lease", "Maya", due="2026-10-02", done="2026-10-02", waits=[lease], priority="high", created="2026-09-20",
               values={budget: 24000, actual: 24000, approver: EXPORTER, approved: True}, area="office",
               comments=[("Signed. Keys on November 1. :)", "2026-10-02", "Maya")])
    hvac = e("Landlord: replace the rooftop HVAC unit", "Lease", "Theo", status="Blocked", start="2026-10-05", due="2026-11-20", waits=[signed], created="2026-10-02", area="office",
             labels=[L["blocked"], L["vendor"]], values={vendor: "Eastgate Commons LLC", contractor: "Coolridge Mechanical"},
             comments=[("Landlord says the unit ships the week of the 16th.", "2026-11-09", "Theo"),
                       ("Not shipped. Coolridge now says December 14. The electricians need the roof curb done before they run the last circuit, so this is holding up {t:Electrical: workshop circuits and lighting}.", "2026-11-23", "Theo"),
                       ("I'll call the landlord myself Thursday. The lease says *before we start*, and we started.", "2026-11-24", "Maya")])
    tip = e("Tenant improvement permit", "Permits", "Theo", start="2026-10-05", due="2026-11-20", done="2026-11-24", waits=[signed], created="2026-10-02",
            values={budget: 4800, actual: 5100, contractor: IB, inspection: w.day(w.off("2026-11-24")), approved: True, quote: "https://example.com/millbrook/permits/TI-26-4471"},
            area="office", logged=[("2026-10-06", 150, "Drawings and forms", "Theo")],
            comments=[("Plan review wanted one more exit sign by the workshop door. Fixed and resubmitted.", "2026-11-12", "Theo"), ("Issued, four days late. Build-out wasn't waiting on it, luckily.", "2026-11-24", "Theo")])
    sign_permit = e("Sign permit", "Permits", "Jasmine", status="Blocked", start="2026-10-20", due="2026-11-30", waits=[signed], created="2026-10-15",
                    labels=[L["blocked"]], values={budget: 650, trades: [TR["Signage"]], quote: "https://example.com/millbrook/permits/SG-26-0912"}, area="front",
                    comments=[("Design review says the sign is 4 square feet too big for the frontage. Options:\n\n- Shrink the letters (cheap, a week)\n- Ask for a variance (a month, maybe)\n\n{@:Maya} I'd shrink it. Proof attached in Files, Brand.", "2026-11-25", "Jasmine"),
                              ("Shrink it. Nobody reads the small print on a sign anyway.", "2026-11-25", "Maya")])
    demo = e("Demolition and cleanup", "Build-out", "Theo", start="2026-11-02", due="2026-11-13", done="2026-11-13", waits=[signed], created="2026-10-20",
             values={budget: 9000, actual: 8600, contractor: IB, trades: [TR["Carpentry"]], approved: True}, area="shop")
    electric = e("Electrical: workshop circuits and lighting", "Build-out", "Theo", status="In progress", start="2026-11-16", due="2026-12-11", waits=[demo, hvac], created="2026-10-20",
                 values={budget: 38000, actual: 21500, contractor: IB, trades: [TR["Electrical"]], approved: True}, area="shop", estimate=60 * 40,
                 logged=[("2026-11-17", 60, "Walkthrough with the electrician", "Theo"), ("2026-11-24", 45, "Outlet placement with Marcus", "Marcus")],
                 comments=[("Outlets every 6 feet along the bench wall, 20 amp, and one 240 V for the compressor. {@:Marcus} confirm the bench layout before Friday?", "2026-11-18", "Theo"),
                           ("Confirmed. Moved the wash bay outlet to the left so it's away from the hose.", "2026-11-19", "Marcus")])
    for i, (sub, st) in enumerate([("Panel upgrade to 400 amps", "Done"), ("Workshop outlets and the 240 V line", "In progress"), ("Track lighting on the sales floor", "Ready")]):
        e(sub, "Build-out", "Theo", parent=electric, status=st, done="2026-11-24" if st == "Done" else None, due=["2026-11-24", "2026-12-04", "2026-12-11"][i], created="2026-11-16")
    plumbing = e("Plumbing: workshop sink and wash bay", "Build-out", "Theo", status="In progress", start="2026-11-23", due="2026-11-27", waits=[demo], created="2026-10-20",
                 values={budget: 14500, actual: 9800, contractor: IB, trades: [TR["Plumbing"]], approved: True}, area="shop", priority="high",
                 comments=[("The wash bay drain needs an oil separator the city didn't ask for last time. Ordered, here Monday.", "2026-11-25", "Theo"),
                           ("So this is late by about a week. Flooring can still start the 14th as long as the separator goes in by the 9th.", "2026-11-30", "Theo")])
    floor = e("Flooring", "Build-out", "Priya", status="Ready", start="2026-12-14", due="2026-12-23", waits=[electric, plumbing], created="2026-10-20",
              values={budget: 18000, contractor: "Summit Floors", trades: [TR["Flooring"]], quote: "https://example.com/summit-floors/quote/E-1180", approved: True}, area="front")
    paint = e("Paint", "Build-out", "Priya", status="Not started", start="2026-12-28", due="2027-01-08", waits=[floor], created="2026-10-20",
              values={budget: 7500, contractor: IB, trades: [TR["Paint"]]}, area="front")
    sign = e("Storefront sign install", "Build-out", "Jasmine", status="Not started", start="2027-01-11", due="2027-01-15", waits=[sign_permit], created="2026-10-20",
             values={budget: 11000, contractor: "Brightway Signs", trades: [TR["Signage"]]}, area="front")
    benches = e("Workshop benches, stands and the wash bay", "Build-out", "Marcus", status="Not started", start="2027-01-18", due="2027-01-22", waits=[paint], created="2026-10-20",
                values={budget: 16000, vendor: "Parkline Tools", trades: [TR["Carpentry"]]}, area="shop", estimate=60 * 24)
    racks = e("Order display racks and slatwall", "Fixtures", "Ruth", start="2026-11-02", due="2026-11-18", done="2026-11-18", created="2026-10-26",
              values={budget: 26000, actual: 25400, vendor: "Rackline Store Fixtures", approved: True, approver: EXPORTER}, area="front",
              logged=[("2026-11-04", 120, "Layout with Priya", "Ruth"), ("2026-11-12", 60, "Quote comparison", "Ruth")])
    arrive = e("Display racks arrive", "Fixtures", "Ruth", status="Not started", due="2027-01-13", waits=[racks], labels=[L["vendor"]], created="2026-11-18", area="front")
    install_racks = e("Install slatwall and racks", "Fixtures", "Priya", status="Not started", start="2027-01-19", due="2027-01-27", waits=[arrive, paint], created="2026-11-18",
                      values={trades: [TR["Carpentry"]]}, area="front", estimate=60 * 30)
    pos = e("POS terminals and store network", "Fixtures", "Felix", status="Not started", start="2027-01-25", due="2027-01-29", waits=[electric], created="2026-11-18",
            values={budget: 9500, trades: [TR["IT"]]}, area="online", estimate=60 * 16)
    e("Security cameras and alarm", "Fixtures", "Nora", status="Ready", start="2027-01-20", due="2027-01-22", values={budget: 4200, vendor: "Keystone Security"}, area="office", created="2026-11-18")
    fire = e("Fire marshal inspection", "Permits", "Theo", status="Ready", due="2027-01-15", time="10:00", waits=[electric], created="2026-11-24",
             values={inspection: w.day(w.off("2027-01-15"))}, area="office", labels=[L["safety"]])
    co = e("Certificate of occupancy", "Permits", "Theo", status="Not started", due="2027-02-10", waits=[fire, install_racks], created="2026-11-24", area="office", priority="high")
    plan = e("Staff plan for Eastgate", "Hiring", "Nora", start="2026-10-26", due="2026-11-06", done="2026-11-05", created="2026-10-20", area="office",
             comments=[("Plan for opening day:\n\n| Role | People | From |\n| --- | ---: | --- |\n| Store manager | 1 | Hired: {@:Priya} |\n| Mechanics | 2 | Jan 11 |\n| Sales | 3 | Jan 25 |\n| Seasonal (spring) | 1 | Mar 1 |\n\nMarcus splits his week between the two workshops until the new mechanics are up to speed.", "2026-11-05", "Nora")])
    e("Hire the Eastgate store manager", "Hiring", "Maya", start="2026-09-21", due="2026-10-23", done="2026-10-19", created="2026-09-15", area="office",
      comments=[("Offer accepted! {@:Priya} starts October 26. Six years running a ski and bike shop up north.", "2026-10-19", "Maya")])
    mech = e("Hire two mechanics for Eastgate", "Hiring", "Marcus", status="In progress", start="2026-11-09", due="2027-01-08", waits=[plan], created="2026-11-05", area="shop",
             comments=[("Candidates are in the Hiring and onboarding project. {t:Candidate: Elif Demir} is the strongest so far.", "2026-11-28", "Marcus")])
    sales = e("Hire three sales associates", "Hiring", "Priya", status="Ready", start="2026-12-01", due="2027-01-22", waits=[plan], created="2026-11-05", area="front")
    train = e("Train the Eastgate team", "Hiring", "Priya", status="Not started", start="2027-02-08", due="2027-02-19", waits=[mech, sales], created="2026-11-05", area="front", estimate=60 * 40,
              checklist=[("POS and returns", False), ("Workshop intake", False), ("Fitting basics", False), ("Opening and closing", False)])
    inv = e("Opening inventory order", "Inventory", "Ruth", status="In progress", start="2026-11-23", due="2026-12-15", created="2026-11-05",
            labels=[L["needs approval"]], values={budget: 140000, actual: 61000, approver: EXPORTER, approved: False, vendor: "Several"}, area="front", assigned=True, priority="high",
            estimate=60 * 20, my_day=True,
            logged=[("2026-11-24", 180, "Road and gravel order", "Ruth"), ("2026-11-27", 120, "Kids and parts", "Ruth"), ("2026-12-01", 90, "E-bike line quotes", "Ruth")],
            comments=[("Placed so far: road, gravel and kids, **$61,000**. Still to place:\n\n- [x] Road and gravel\n- [x] Kids\n- [ ] Parts and accessories\n- [ ] Apparel\n- [ ] E-bikes (needs your OK, {@:Maya})\n\nThe e-bike line is $38,000 on its own. Numbers in {p:Eastgate opening#Budget}.", "2026-12-01", "Ruth")])
    for sub, st in [("Bikes: road and gravel", "Done"), ("Bikes: kids", "Done"), ("Parts and accessories", "In progress"), ("Apparel", "Ready")]:
        e(sub, "Inventory", "Ruth", parent=inv, status=st, done="2026-11-27" if st == "Done" else None, due="2026-12-15", created="2026-11-23")
    fleet = e("E-bike demo fleet", "Inventory", "Ruth", status="Ready", due="2027-01-29", waits=[inv], values={budget: 18000}, area="front", created="2026-11-23")
    receive = e("Receive and tag inventory", "Inventory", "Ava", status="Not started", start="2027-02-01", due="2027-02-12", waits=[inv, install_racks], area="front", created="2026-11-23", estimate=60 * 32)
    soft = e("Soft open: friends and family", "Launch", "Priya", status="Not started", due="2027-02-20", waits=[train, receive, co, pos], priority="high", created="2026-11-05", area="front")
    press = e("Press release and local media", "Launch", "Jasmine", status="Not started", start="2027-02-22", due="2027-02-26", waits=[soft], area="front", created="2026-11-05")
    grand = e("Grand opening weekend", "Launch", "Maya", status="Not started", start="2027-03-06", due="2027-03-07", waits=[soft, press, sign], priority="high", created="2026-11-05",
              values={budget: 6000}, area="front", checklist=[("Ribbon and scissors", False), ("Food truck", False), ("Raffle: an e-bike", False), ("Extra mechanics on the stands", False)])
    del fleet, benches
    for day, note in [("2026-11-09", "Opening stand-up"), ("2026-11-16", "Opening stand-up"), ("2026-11-23", "Opening stand-up"), ("2026-11-30", "Opening stand-up")]:
        w.log_project_time(eg, w.off(day), 45, note, "Theo")
        w.log_project_time(eg, w.off(day), 45, note, "Priya")

    # Marketing.
    mkt = w.project("Spring catalog and campaign", icon="lucide:palette", color="pink",
                    description="The spring catalog, the grand opening campaign, and what goes out every week. Jasmine runs it.",
                    statuses=[("Idea", "backlog"), ("Drafting", "todo"), ("In review", "in-progress"), ("Scheduled", "in-progress"), ("Published", "done"), ("Dropped", "canceled")])
    channel, CH = w.choices("Channel", ["Email", "Instagram", "Print", "Website", "Radio", "In store"], multi=True, project=mkt)
    spend = w.field("Budget", "number", project=mkt)
    publish = w.field("Publish on", "date", project=mkt)
    asset = w.field("Asset", "url", project=mkt)

    def mk(title, who, **kw):
        return task(title, mkt, who, **kw)

    mk("Winter tune-up special", "Jasmine", status="Published", done="2026-11-02", due="2026-11-02", area="shop", loc="Both stores", estimate=180, created="2026-10-15",
       values={channel: [CH["Email"], CH["In store"]], spend: 300, publish: w.day(w.off("2026-11-02"))}, logged=[("2026-10-28", 150, "Email and posters", "Jasmine")])
    mk("Holiday gift guide", "Jasmine", status="Published", done="2026-11-16", start="2026-11-02", due="2026-11-16", area="online", loc="Online", estimate=480, created="2026-10-20",
       values={channel: [CH["Email"], CH["Website"]], spend: 600, publish: w.day(w.off("2026-11-16"))}, logged=[("2026-11-09", 240, "Copy and photos", "Jasmine"), ("2026-11-13", 120, "Product picks", "Ava")])
    bf = mk("Black Friday weekend", "Ava", status="Published", done="2026-11-30", start="2026-11-27", due="2026-11-30", area="front", loc="Both stores", estimate=600, created="2026-10-25",
            values={channel: [CH["Email"], CH["Instagram"], CH["In store"]], spend: 2500, publish: w.day(w.off("2026-11-27"))},
            logged=[("2026-11-27", 480, "On the floor", "Ava"), ("2026-11-28", 480, "On the floor", "Diego")],
            comments=[("Weekend numbers:\n\n| | This year | Last year |\n| --- | ---: | ---: |\n| Store sales | $48,200 | $41,900 |\n| Online sales | $17,600 | $12,300 |\n| Service bookings | 86 | 61 |\n\nThe chart is in Files. {@:Jasmine} the gift guide email did most of the online lift.", "2026-11-30", "Ava")])
    radio = mk("Radio spot for the grand opening", "Jasmine", status="In review", due="2026-12-11", area="front", loc="Eastgate", estimate=360, created="2026-11-10",
               labels=[L["needs approval"]], values={channel: [CH["Radio"]], spend: 4500, approver: EXPORTER, publish: w.day(w.off("2027-02-22"))}, my_day=True, assigned=True, priority="high",
               logged=[("2026-11-20", 120, "Script", "Jasmine"), ("2026-11-30", 90, "Studio session", "Jasmine")],
               comments=[("Draft 2 of the jingle is in Files, under the same name: draft 1 is still there in its versions. Thirty seconds, ends on the address.", "2026-11-30", "Jasmine"),
                         ("Better. Can the last note hang a beat longer? Otherwise approved.", "2026-12-01", "Maya")])
    picks = mk("Spring catalog: pick the 40 bikes", "Ruth", status="Drafting", start="2026-12-07", due="2026-12-18", area="front", loc="Both stores", estimate=600, created="2026-11-20",
               values={channel: [CH["Print"], CH["Website"]]})
    shoot = mk("Spring catalog: photo shoot", "Jasmine", status="Scheduled", start="2027-01-09", due="2027-01-10", waits=[picks], area="front", estimate=960, created="2026-11-20",
               values={channel: [CH["Print"], CH["Website"]], spend: 3200, vendor: "Pinewood Studio", asset: "https://example.com/pinewood/bramblewood-spring"})
    layout = mk("Spring catalog: layout and copy", "Jasmine", status="Drafting", start="2027-01-11", due="2027-01-29", waits=[shoot], area="front", estimate=1800, created="2026-11-20",
                values={channel: [CH["Print"]]})
    mk("Spring catalog: print 5,000 copies", "Jasmine", status="Idea", start="2027-02-01", due="2027-02-12", waits=[layout], area="front", created="2026-11-20",
       labels=[L["needs approval"]], values={channel: [CH["Print"]], spend: 7800, vendor: "Lakeshore Printing", approver: EXPORTER}, assigned=True, priority="high")
    mk("Grand opening: email series", "Jasmine", status="Idea", start="2027-02-01", due="2027-03-05", waits=[soft], area="online", loc="Eastgate", created="2026-11-20",
       values={channel: [CH["Email"]], spend: 0}, checklist=[("Save the date", False), ("Meet the team", False), ("The ride", False), ("This weekend!", False)])
    w.repeating("Instagram: build-out progress post", "FREQ=WEEKLY;BYDAY=FR", project=mkt, past_dues=["2026-11-06", "2026-11-13", "2026-11-20", "2026-11-27"],
                status="Drafting", due="2026-12-04", values={lead: LEAD["Jasmine Cole"], channel: [CH["Instagram"]]}, labels=[AREA["online"]], estimate=45)
    mk("Billboard on Route 9", "Jasmine", status="Dropped", done="2026-10-30", created="2026-10-01", values={spend: 9000},
       comments=[("Nine thousand for a month. The radio spot reaches more of the people who'd actually drive to Eastgate.", "2026-10-30", "Maya")])

    # The online store.
    web = w.project("Online store relaunch", icon="lucide:code", color="cyan",
                    description="Moving the online store to a new platform with in-store pickup at either store and service booking. Launch January 18. Felix builds it; Ava owns the product content.",
                    statuses=[("Backlog", "backlog"), ("To do", "todo"), ("In progress", "in-progress"), ("In review", "in-progress"), ("Done", "done"), ("Won't do", "canceled")])
    component, COMP = w.choices("Component", ["Catalog", "Cart and checkout", "Search", "Accounts", "Service booking", "Infrastructure"], project=web)
    points = w.field("Points", "number", project=web)
    pr = w.field("Pull request", "url", project=web)
    release, REL = w.choices("Release", ["Launch", "After launch"], project=web)

    def wb(title, who, comp, pts, **kw):
        vals = kw.pop("values", {})
        vals.update({component: COMP[comp], points: pts})
        vals.setdefault(release, REL["Launch"])
        return task(title, web, who, area="online", loc="Online", values=vals, **kw)

    platform = wb("Pick the new store platform", "Felix", "Infrastructure", 3, start="2026-09-08", due="2026-09-18", done="2026-09-17", estimate=900, created="2026-09-01",
                  logged=[("2026-09-10", 240, "Trials", "Felix"), ("2026-09-15", 180, "Comparison", "Felix")],
                  comments=[("Going with the open source cart on our own server. Notes in {p:Store relaunch tech notes#Why this stack}.", "2026-09-17", "Felix")])
    importer = wb("Product data import from the POS", "Felix", "Catalog", 8, start="2026-09-21", due="2026-10-16", done="2026-10-16", waits=[platform], estimate=1800, created="2026-09-17",
                  values={pr: "https://example.com/git/bramblewood/store/pull/42"},
                  logged=[("2026-09-24", 300, "", "Felix"), ("2026-10-01", 360, "", "Felix"), ("2026-10-08", 300, "", "Felix"), ("2026-10-14", 240, "Edge cases: sizes", "Felix")])
    wb("Load test before Black Friday", "Felix", "Infrastructure", 3, start="2026-11-16", due="2026-11-20", done="2026-11-20", waits=[importer], estimate=480, created="2026-11-01",
       logged=[("2026-11-19", 300, "", "Felix")], comments=[("Held 400 checkouts a minute with the cache warm. The old store fell over at 60.", "2026-11-20", "Felix")])
    booking = wb("Service booking page", "Felix", "Service booking", 8, status="In progress", start="2026-11-23", due="2026-12-11", waits=[importer], estimate=1800, created="2026-11-01",
                 logged=[("2026-11-24", 300, "", "Felix"), ("2026-11-30", 240, "Time slots per store", "Felix")],
                 comments=[("{@:Marcus} what's the most tune-ups the Millbrook bench can take in a day? I'm capping the slots.", "2026-11-30", "Felix"),
                           ("Eight tunes or two overhauls plus four tunes. Eastgate the same once both mechanics start.", "2026-11-30", "Marcus")])
    pickup = wb("Checkout: in-store pickup at either store", "Felix", "Cart and checkout", 5, status="In review", start="2026-11-30", due="2026-12-04", waits=[importer], estimate=900, created="2026-11-01",
                values={pr: "https://example.com/git/bramblewood/store/pull/57"}, logged=[("2026-12-01", 240, "", "Felix")],
                comments=[("Ready for review. The rule for which store can promise a pickup:\n\n```go\nfunc canPickUp(store Store, item Item, qty int) bool {\n\treturn store.OnHand(item.SKU)-store.Held(item.SKU) >= qty\n}\n```\n\n{@:Theo} can you try a pickup at Millbrook on the staging site?", "2026-12-01", "Felix"),
                          ("Tried three. One thing: the confirmation email says *Eastgate* for a Millbrook order. Screenshot in Files.", "2026-12-02", "Theo")])
    bug = wb("Bug: the cart drops the e-bike battery add-on", "Felix", "Cart and checkout", 3, status="In progress", due="2026-12-03", priority="urgent", created="2026-11-29",
             labels=[L["customer waiting"]], estimate=240, logged=[("2026-12-01", 90, "Reproduced it", "Felix")],
             comments=[("Steps:\n\n1. Add an e-bike\n2. Add the spare battery from the *Goes with* box\n3. Change the bike's size\n\nThe battery disappears. Two customers called about it over the weekend.", "2026-11-29", "Ava"),
                       ("Found it: changing the size makes a new cart line, and add-ons hang off the old one. Fix is small.", "2026-12-01", "Felix")])
    search = wb("Search: filter by frame size and wheel size", "Felix", "Search", 5, status="To do", start="2026-12-07", due="2026-12-18", waits=[importer], estimate=900, created="2026-11-01")
    finder = wb("Size finder widget", "Felix", "Catalog", 5, status="To do", start="2026-12-14", due="2027-01-08", waits=[search], estimate=900, created="2026-11-01",
                notes="The first cut is size-finder.js in Files. Heights from {p:Workshop standards#Fitting}.")
    content = wb("Product photos and copy for 300 items", "Ava", "Catalog", 8, status="In progress", start="2026-11-09", due="2026-12-23", estimate=60 * 30, created="2026-11-01",
                 logged=[("2026-11-12", 240, "Road bikes", "Ava"), ("2026-11-19", 240, "Gravel", "Ava"), ("2026-11-26", 180, "Kids", "Diego")])
    redirects = wb("Redirects from the old store's addresses", "Felix", "Infrastructure", 2, status="To do", due="2027-01-12", estimate=240, created="2026-11-01")
    a11y = wb("Accessibility check before launch", "Felix", "Infrastructure", 3, status="To do", start="2027-01-11", due="2027-01-14", estimate=480, created="2026-11-01")
    launch = wb("Launch the new online store", "Felix", "Infrastructure", 1, status="To do", due="2027-01-18", waits=[pickup, booking, search, redirects, bug, content, a11y], priority="high", created="2026-11-01",
                checklist=[("Freeze the old store's catalog", False), ("Final import", False), ("Switch the address over", False), ("Watch the first hundred orders", False)])
    wb("Gift cards that work in both stores", "Felix", "Cart and checkout", 5, status="Backlog", values={release: REL["After launch"]}, created="2026-11-01")
    wb("Wishlist", "Felix", "Accounts", 3, status="Won't do", done="2026-11-15", values={release: REL["After launch"]}, created="2026-10-01",
       comments=[("Nobody asked for it, and it would mean accounts for everyone. Dropping.", "2026-11-15", "Maya")])
    del finder, launch

    # Hiring.
    hire = w.project("Hiring and onboarding", icon="lucide:users", color="purple",
                     description="Six people to hire for Eastgate this winter, and getting everyone new set up. Nora runs it.",
                     statuses=[("Applied", "backlog"), ("Phone screen", "todo"), ("Trial day", "in-progress"), ("Offer", "in-progress"), ("Hired", "done"), ("Passed", "canceled"),
                               ("To do", "todo"), ("Doing", "in-progress"), ("Done", "done")])
    role, ROLE = w.choices("Role", ["Mechanic", "Sales associate", "Store manager", "Seasonal mechanic"], project=hire)
    start_date = w.field("Start date", "date", project=hire)
    rating = w.field("Rating", "number", project=hire)
    resume = w.field("Resume", "url", project=hire)
    refs = w.field("References checked", "checkbox", project=hire)
    cands = [("Priya Raman", "Store manager", "Hired", 5.0, "2026-10-26", "2026-10-19"), ("Owen Park", "Seasonal mechanic", "Hired", 4.0, "2026-11-02", "2026-10-28"),
             ("Elif Demir", "Mechanic", "Offer", 4.5, "2027-01-11", None), ("Caleb Nwosu", "Mechanic", "Trial day", 4.0, None, None),
             ("Rosa Lindgren", "Mechanic", "Phone screen", None, None, None), ("Tomas Herrera", "Mechanic", "Applied", None, None, None),
             ("Kira Watanabe", "Mechanic", "Passed", 2.5, None, "2026-11-20"), ("Ben Adler", "Sales associate", "Phone screen", None, None, None),
             ("Mia Kowal", "Sales associate", "Applied", None, None, None), ("Andre Silva", "Sales associate", "Trial day", 4.0, None, None),
             ("Grace Huang", "Sales associate", "Applied", None, None, None), ("Jonah Pike", "Sales associate", "Passed", 3.0, None, "2026-11-25")]
    for i, (name, rl, st, score, starts, closed) in enumerate(cands):
        vals = {role: ROLE[rl], resume: f"https://example.com/applicants/{i + 101}"}
        if score is not None:
            vals[rating] = score
        if starts:
            vals[start_date] = w.day(w.off(starts))
        if st in ("Offer", "Hired"):
            vals[refs] = st == "Hired"
        who = "Marcus" if "echanic" in rl else "Priya" if rl == "Sales associate" else "Maya"
        due = {"Trial day": "2026-12-04" if rl == "Mechanic" else "2026-12-09", "Offer": "2026-12-04", "Phone screen": "2026-12-07"}.get(st)
        task(f"Candidate: {name}", hire, who, area="office", status=st, done=closed, due=due, values=vals, created="2026-11-10" if not closed else "2026-09-25")
    elif_ = w.task_names["Candidate: Elif Demir"]
    w.comment(elif_, "Trial day notes:\n\n- Trued a wheel faster than I do\n- Talked a customer *out* of a new cassette they didn't need\n- Asked good questions about the e-bike diagnostics\n\nOffer: **$26 an hour**, start January 11. {@:Nora} can you send it?", "2026-11-27", "Marcus")
    w.comment(elif_, "Sent. References: one done, one to call back.", "2026-11-30", "Nora")
    w.comment(w.task_names["Candidate: Caleb Nwosu"], "Trial day Friday the 4th with Lena on the Millbrook bench.", "2026-12-01", "Marcus")
    task("Post the Eastgate jobs", hire, "Nora", area="office", status="Done", done="2026-11-09", due="2026-11-09", estimate=120, created="2026-11-05",
         logged=[("2026-11-09", 100, "Three boards and the shop window", "Nora")])
    onboard = task("Onboard Owen Park", hire, "Marcus", area="shop", status="Done", done="2026-11-13", start="2026-11-02", due="2026-11-13", created="2026-10-28",
                   checklist=[("Paperwork and payroll", True), ("Tool kit and apron", True), ("Shadow Marcus for a week", True), ("First solo tune-up", True)])
    del onboard
    handbook_task = task("Update the employee handbook for two stores", hire, "Nora", area="office", status="Doing", start="2026-11-16", due="2026-12-18", estimate=600, created="2026-11-10",
                         logged=[("2026-11-18", 120, "", "Nora"), ("2026-11-25", 90, "", "Nora")],
                         comments=[("New sections: which store you report to, covering shifts across stores, and the van. Draft is the wiki page {p:Employee handbook}; comments there, please.", "2026-11-25", "Nora")])

    # The workshop.
    shop = w.project("Workshop", icon="lucide:wrench", color="orange",
                     description="Service tickets at the Millbrook bench, and the jobs that keep the workshop running. Marcus runs it.",
                     statuses=[("Checked in", "todo"), ("Waiting on parts", "in-progress"), ("In the stand", "in-progress"), ("Ready for pickup", "in-progress"),
                               ("Picked up", "done"), ("Canceled", "canceled")])
    ticket = w.field("Ticket", "number", project=shop)
    bike_f = w.field("Bike", "text", project=shop)
    service, SV = w.choices("Service", ["Basic tune", "Full overhaul", "Flat fix", "Wheel true", "E-bike diagnosis", "Bike fit"], project=shop)
    customer = w.field("Customer", "text", project=shop)
    promised = w.field("Promised", "date", project=shop)
    parts = w.field("Parts cost", "number", project=shop)
    ordered = w.field("Parts ordered", "checkbox", project=shop)
    minutes = {"Basic tune": 60, "Full overhaul": 240, "Flat fix": 20, "Wheel true": 45, "E-bike diagnosis": 90, "Bike fit": 120}
    people = ["Anna Ferris", "Ravi Patel", "Joel Martin", "Dee Okoro", "Lucas Brandt", "Hana Sato", "Peter Vance", "Iris Molina", "Noah Kemp", "Sara Quinn",
              "Tariq Aziz", "Ellen Shaw", "Victor Lund", "Maya Chen", "Oscar Diaz", "Lila Grant", "Ben Hollis", "June Park", "Carl Webb", "Nina Ross"]
    bikes = ["Trailhead 29 hardtail", "Ridgeline gravel 54", "City commuter 3-speed", "Kids' 20 inch", "Vintage steel road", "E-cargo longtail", "Carbon road 56",
             "Folding 16 inch", "Fat bike", "Tandem", "Cyclocross 52", "Hybrid 7-speed"]
    kinds = ["Basic tune", "Basic tune", "Flat fix", "Full overhaul", "Wheel true", "E-bike diagnosis", "Basic tune", "Bike fit", "Flat fix", "Basic tune"]
    mechanics = ["Marcus", "Lena", "Sam", "Owen"]
    tickets = {}
    for i in range(40):
        day = w.off("2026-10-05") + i * 2 - (i % 3)
        kind_name = kinds[i % len(kinds)]
        who = mechanics[(i * 7) % 4 if i > 14 else (i * 5) % 3]
        mins = minutes[kind_name]
        cust = people[i % len(people)]
        bike = bikes[(i * 5) % len(bikes)]
        if day < -6:
            st, done = ("Canceled" if i in (9, 23) else "Picked up"), -day + 0.3
        elif day < -1:
            st, done = ["Ready for pickup", "Picked up", "In the stand"][i % 3], None
        elif day <= 2:
            st, done = ["In the stand", "Waiting on parts", "Checked in"][i % 3], None
        else:
            st, done = "Checked in", None
        if st == "Picked up":
            done = max(-day - 1, 0.3)
        vals = {ticket: 4100 + i, bike_f: bike, service: SV[kind_name], customer: cust, promised: w.day(day + 2)}
        if kind_name in ("Full overhaul", "E-bike diagnosis") or st == "Waiting on parts":
            vals[parts] = [86.5, 142.0, 38.75, 219.0][i % 4]
            vals[ordered] = st != "Checked in"
        logged = [(min(day + 1, 0), mins + (i % 4) * 10, "", who)] if st in ("Picked up", "Ready for pickup") else ()
        tickets[i] = task(f"#{4100 + i} {cust}: {kind_name.lower()}", shop, who, area="shop", loc="Millbrook", status=st, done=done if st in ("Picked up", "Canceled") else None,
                          due=day + 2, estimate=mins, created=max(-day, 0) + 0.2, values=vals, logged=logged,
                          labels=[L["customer waiting"]] if st in ("Waiting on parts",) or (i % 9 == 0 and st != "Picked up") else [],
                          priority="high" if kind_name == "E-bike diagnosis" and st not in ("Picked up", "Canceled") else "none",
                          checklist=[("Photo of the bike", True), ("Quote approved", st != "Checked in"), ("Test ride", st in ("Ready for pickup", "Picked up"))] if i % 3 == 0 else ())
    w.comment(tickets[35], "Motor throws error 31 under load. Checked the connector first: corroded. New harness ordered, **$142**, here Friday. Customer OK'd the quote by phone.", "2026-11-30", "Lena")
    w.comment(tickets[35], "{@:Ava} can you call her Friday morning to set a pickup time?", "2026-12-01", "Lena")
    w.comment(tickets[34], "Rear hub bearings were shot. Replaced both sides while it was open, no charge for the second.", "2026-11-28", "Sam")
    w.comment(tickets[31], "Customer asked for the old tires back. They're on the hook by the door.", "2026-11-26", "Owen")
    w.comment(tickets[12], "Warranty frame crack, photos sent to the maker.\n\n- [x] Photos\n- [x] Claim form\n- [ ] Replacement frame shipped", "2026-11-02", "Marcus")
    w.repeating("Clean and lube the workshop stands", "FREQ=WEEKLY;BYDAY=FR", project=shop, past_dues=["2026-11-13", "2026-11-20", "2026-11-27"], status="Checked in",
                due="2026-12-04", values={lead: LEAD["Sam Whitaker"]}, labels=[AREA["shop"]], estimate=30)
    w.repeating("Calibrate the torque wrenches", "FREQ=MONTHLY;BYMONTHDAY=1", project=shop, past_dues=["2026-10-01", "2026-11-01"], status="Checked in", due="2026-12-01",
                values={lead: LEAD["Marcus Odell"]}, labels=[AREA["shop"], L["safety"]], estimate=45, priority="medium",
                checklist=[("5 Nm wrench", False), ("Click wrench, 20 to 100 Nm", False), ("Log the readings", False)])
    w.repeating("Drain the compressor", "FREQ=WEEKLY;BYDAY=MO", project=shop, past_dues=["2026-11-16", "2026-11-23", "2026-11-30"], status="Checked in", due="2026-12-07",
                values={lead: LEAD["Owen Park"]}, labels=[AREA["shop"]], estimate=10)
    w.repeating("Inspect the rental fleet", "FREQ=MONTHLY;BYMONTHDAY=15", project=shop, past_dues=["2026-10-15", "2026-11-15"], status="Checked in", due="2026-12-15",
                values={lead: LEAD["Lena Fischer"]}, labels=[AREA["shop"], L["safety"]], estimate=120)
    task("Winter tune-up rush: extra bench hours", shop, "Marcus", area="shop", status="In the stand", start="2026-11-02", due="2026-12-19", estimate=60 * 20, created="2026-10-28",
         notes="Owen is on the bench Tuesday to Saturday until the rush ends. Booking page caps come from here: {t:Service booking page}.")

    # Bookkeeping.
    books = w.project("Bookkeeping and payroll", icon="lucide:piggy-bank", color="lime",
                      description="Payroll every other Friday, the month-end close, sales tax, and the Eastgate budget. Harold does this Mondays and Thursdays.",
                      statuses=[("To do", "todo"), ("Waiting on docs", "in-progress"), ("In progress", "in-progress"), ("Filed", "done"), ("Not needed", "canceled")])
    amount = w.field("Amount", "number", project=books)
    period, PER = w.choices("Period", ["September", "October", "November", "December", "Q3", "Q4", "2026"], project=books)
    recon = w.field("Reconciled", "checkbox", project=books)
    file_by = w.field("File by", "date", project=books)

    def bk(title, **kw):
        return task(title, books, kw.pop("who", "Harold"), area="office", loc="Both stores", **kw)
    closing = [("Bank feeds", True), ("Card payouts matched", True), ("Inventory adjusted", True), ("Payroll journal", True), ("Owner review", True)]
    for mo, per, due, done in [("September", "September", "2026-10-08", "2026-10-07"), ("October", "October", "2026-11-09", "2026-11-10")]:
        bk(f"Close {mo}", status="Filed", due=due, done=done, values={period: PER[per], recon: True}, checklist=closing, estimate=480, created=due,
           logged=[(due, 300, "Close", "Harold"), (done, 120, "Review", "Maya")])
    bk("Close November", status="In progress", start="2026-12-01", due="2026-12-08", values={period: PER["November"], recon: False}, estimate=480, created="2026-11-30",
       checklist=[(c, i < 2) for i, (c, _) in enumerate(closing)], logged=[("2026-12-01", 150, "Bank feeds", "Harold")],
       comments=[("{@:Ruth} I need the Eastgate inventory invoices by Friday to accrue them.", "2026-12-01", "Harold")])
    w.repeating("Run payroll", "FREQ=WEEKLY;INTERVAL=2;BYDAY=FR", project=books, past_dues=["2026-10-23", "2026-11-06", "2026-11-20"], status="To do", due="2026-12-04",
                values={lead: LEAD["Harold Nguyen"], amount: 31800, location: LOC["Both stores"]}, labels=[AREA["office"]], estimate=90, priority="high",
                checklist=[("Hours from the time clock", False), ("New starters: Owen", False), ("Approve", False)], reminders=[w.remind("2026-12-03", "17:00")])
    bk("Sales tax: Q3 return", status="Filed", due="2026-10-31", done="2026-10-27", values={period: PER["Q3"], amount: 18420.55, file_by: w.day(w.off("2026-10-31"))}, created="2026-10-01")
    bk("Sales tax: Q4 return", status="To do", start="2027-01-04", due="2027-01-31", values={period: PER["Q4"], file_by: w.day(w.off("2027-01-31"))}, created="2026-10-27")
    w.repeating("Eastgate budget against actual", "FREQ=MONTHLY;BYMONTHDAY=10", project=books, past_dues=["2026-10-10", "2026-11-10"], status="To do", due="2026-12-10",
                values={lead: LEAD["Harold Nguyen"]}, labels=[AREA["office"]], estimate=60,
                notes="Compare the Eastgate budget table with the books: {p:Eastgate opening#Budget}.")
    bk("Equipment loan for Eastgate", who="Maya", status="Filed", due="2026-09-25", done="2026-09-24", values={amount: 120000, approver: EXPORTER, approved: True}, created="2026-09-01",
       labels=[L["needs approval"]], comments=[("Approved at 6.9% over five years. The bank wants the opening budget every quarter.", "2026-09-24", "Maya")])
    bk("Insurance for the second location", who="Nora", status="Filed", due="2026-10-30", done="2026-10-28", values={amount: 4860, vendor: "Granite Shield Insurance"}, created="2026-10-02")
    bk("Year-end inventory count", status="To do", due="2026-12-31", values={period: PER["2026"]}, estimate=60 * 12, created="2026-11-20",
       checklist=[("Millbrook floor", False), ("Millbrook workshop parts", False), ("Eastgate stockroom", False), ("Count sheets to Harold", False)])
    bk("1099s for contractors", status="To do", due="2027-01-29", values={period: PER["2026"]}, created="2026-11-20")

    # Events.
    ev = w.project("Events", icon="lucide:calendar", color="amber",
                   description="Shop rides, clinics and the grand opening ride. Ava runs them.",
                   statuses=[("Idea", "backlog"), ("Planning", "todo"), ("Confirmed", "in-progress"), ("Done", "done"), ("Canceled", "canceled")])
    venue = w.field("Venue", "text", project=ev)
    riders = w.field("Expected riders", "number", project=ev)
    permit_link = w.field("Permit", "url", project=ev)

    def evt(title, who, **kw):
        return task(title, ev, who, area="front", **kw)
    evt("Fall gravel ride", "Ava", status="Done", due="2026-10-10", done="2026-10-10", time="08:00", loc="Millbrook", estimate=480, created="2026-09-01",
        values={venue: "Millbrook store to Quarry Lake", riders: 64, cost: 850}, logged=[("2026-10-10", 420, "Ride day", "Ava"), ("2026-10-10", 420, "Sweep rider", "Sam")],
        comments=[("64 riders, two flats, one dropped chain, zero crashes. Next year we need more coffee at the halfway stop.", "2026-10-10", "Ava")])
    evt("Winter maintenance clinic", "Marcus", status="Confirmed", due="2026-12-12", time="10:00", loc="Millbrook", values={venue: "Millbrook workshop", riders: 20}, created="2026-11-10",
        checklist=[("Sign-up sheet", True), ("Chains and lube for practice", False), ("Coffee and pastries", False)], reminders=[w.remind_ahead("2026-12-12", "18:00", 1440)])
    evt("Holiday open house", "Ava", status="Confirmed", due="2026-12-19", time="16:00", loc="Millbrook", values={venue: "Millbrook store", riders: 80, cost: 600}, created="2026-11-10")
    w.repeating("Saturday shop ride", "FREQ=WEEKLY;BYDAY=SA", project=ev, past_dues=["2026-11-07", "2026-11-14", "2026-11-21", "2026-11-28"], status="Confirmed",
                due="2026-12-05", time="08:30", values={lead: LEAD["Diego Santos"], venue: "Millbrook store", riders: 15}, labels=[AREA["front"]])
    evt("Grand opening ride", "Ava", status="Planning", due="2027-03-07", time="09:00", loc="Eastgate", waits=[soft], created="2026-11-20",
        values={venue: "Eastgate store to Millbrook and back", riders: 150, permit_link: "https://example.com/millbrook/events/permit-2027-031"},
        comments=[("Route option: 18 miles on the river path, one road crossing. Needs a police detail for the crossing. {@:Theo} budget line?", "2026-11-28", "Ava")])
    evt("Kids' bike safety day", "Diego", status="Idea", loc="Eastgate", created="2026-11-20", values={venue: "Eastgate parking lot"})

    # The inbox.
    w.task("Call the bank about the line of credit", due="2026-12-04", time="09:30", priority="high", assigned=True, created="2026-11-30", my_day=True, labels=[AREA["office"]],
           reminders=[w.remind_ahead("2026-12-04", "17:30", 30)])
    w.task("Thank-you lunch for the build-out crew", due="2026-12-18", assigned=True, created="2026-11-25", labels=[AREA["front"]])
    w.task("Read Nora's handbook draft", due="2026-12-09", assigned=True, created="2026-11-25", waits=[handbook_task], labels=[AREA["office"]])
    w.task("Idea: loyalty card that works in both stores", created="2026-11-12")

    # Views.
    timeline = w.view("Eastgate opening plan", "timeline", project=eg, filter={"projects": [eg], "showDone": True},
                      display={"timeline": {"zoom": "month"}, "group": {"by": "field", "field": phase}, "sort": [{"by": "start", "dir": "asc"}, {"by": "due", "dir": "asc"}],
                               "fields": {"list": {"show": [lead]}}})
    table = w.view("Eastgate budget", "table", project=eg, filter={"projects": [eg], "showDone": True},
                   display={"group": {"by": "field", "field": phase}, "sort": [{"by": "due", "dir": "asc"}],
                            "fields": {"table": {"show": ["status", "due", "label_group:Area"], "hide": [location, cost, vendor, approver, link, quote, inspection]}},
                            "table": {"order": ["status", lead, "due", budget, actual, contractor, approved, "label_group:Area", trades],
                                      "widths": [{"col": "title", "px": 320}, {"col": lead, "px": 150}, {"col": budget, "px": 110}, {"col": actual, "px": 110}, {"col": contractor, "px": 190}],
                                      "summaries": [{"col": budget, "fn": "sum"}, {"col": actual, "fn": "sum"}, {"col": approved, "fn": "filled"}, {"col": "status", "fn": "bar"}, {"col": "due", "fn": "range"}]}})
    board = w.view("This week by area", "board", filter={"due": "week"},
                   display={"columns": {"by": "label_group", "group": "Area"}, "sort": [{"by": "due", "dir": "asc"}],
                            "fields": {"board": {"show": [lead, "project", "due", "checklist"]}}})
    waiting = w.view("Waiting on someone", "list", filter={"labels": [L["blocked"], L["vendor"], L["customer waiting"]]},
                     display={"group": {"by": "project"}, "sort": [{"by": "due", "dir": "asc"}], "fields": {"list": {"show": [lead, "due", "labels"]}}})
    report = w.view("Eastgate progress", "report", filter={"projects": [eg], "showDone": True},
                    display={"report": {"tab": "status", "period": "months3", "from": None, "to": None, "project": eg}})
    del waiting

    # Automations: they come in switched off; Settings, Automations turns each on.
    w.automation("New service tickets get the workshop label and a reminder to text",
                 {"when": {"on": "created"}, "then": [{"do": "add_label", "value": AREA["shop"]}, {"do": "subtask", "value": "Text the customer when it's ready"}]}, project=shop)
    w.automation("Blocked opening work is flagged",
                 {"when": {"on": "status", "value": w.project_statuses[eg]["Blocked"]},
                  "then": [{"do": "add_label", "value": L["blocked"]}, {"do": "priority", "value": "high"},
                           {"do": "comment", "value": "Moved to Blocked. Say who or what it's waiting for, and add it under Blocked by."}]}, project=eg)
    w.automation("Approvals go to Maya",
                 {"when": {"on": "label", "value": L["needs approval"]}, "then": [{"do": "assign", "value": EXPORTER}, {"do": "priority", "value": "high"}]})
    w.automation("Late opening work comes up at stand-up",
                 {"when": {"on": "due", "value": "overdue"}, "config": {"filter": {"projects": [eg]}},
                  "then": [{"do": "priority", "value": "urgent"}, {"do": "comment", "value": "This slipped past its date. Bring it to Monday's opening stand-up."}]})

    # Templates.
    tid = w.id()
    st_ids = [w.id() for _ in range(5)]
    f_phase, f_budget = w.id(), w.id()
    phases = ["Lease", "Permits", "Build-out", "Fixtures", "Launch"]
    opts = [(sd.slug_of(p), p, c) for p, c in zip(phases, ["blue", "purple", "orange", "teal", "green"])]
    tasks_ids = [w.id() for _ in range(9)]
    main_id, runbook = w.id(), w.id()
    tt = [("Find and sign the lease", 0, 0, 30, [], "Lease", 600), ("Permits", 1, 30, 75, [0], "Permits", 300),
          ("Build-out", 1, 45, 120, [0], "Build-out", None), ("Order fixtures", 1, 60, 75, [0], "Fixtures", 240),
          ("Install fixtures", 1, 120, 135, [2, 3], "Fixtures", 1200), ("Hire and train the team", 1, 90, 150, [0], "Launch", 1800),
          ("Opening inventory", 1, 100, 140, [3], "Launch", 1200), ("Soft open", 1, None, 155, [4, 5, 6, 1], "Launch", None),
          ("Grand opening", 1, 168, 169, [7], "Launch", 480)]
    w.template("project", "New store opening", dict(v=1, project=dict(
        id=tid, name="New store opening", description="From the lease to the grand opening, about six months. Set the first date and the rest follows.",
        icon="lucide:flag", color="green",
        statuses=[dict(id=st_ids[0], name="Not started", category="backlog"), dict(id=st_ids[1], name="Ready", category="todo"),
                  dict(id=st_ids[2], name="In progress", category="in-progress"), dict(id=st_ids[3], name="Blocked", category="in-progress"),
                  dict(id=st_ids[4], name="Done", category="done")],
        fields=[dict(id=f_phase, name="Phase", type="select", options=[dict(id=i, name=n, color=c) for i, n, c in opts]),
                dict(id=f_budget, name="Budget", type="number", options=[])],
        views=[dict(name="Plan", type="timeline", filter={"projects": [tid], "showDone": True}, display={"timeline": {"zoom": "month"}, "group": {"by": "field", "field": f_phase}}),
               dict(name="Budget", type="table", filter={"projects": [tid], "showDone": True},
                    display={"group": {"by": "field", "field": f_phase}, "table": {"order": ["status", "due", f_budget], "summaries": [{"col": f_budget, "fn": "sum"}]}})],
        pages=[dict(id=main_id, parent=None, title="", body="## The store\n\nAddress, size, rent.\n\n## Budget\n\n| Phase | Budget |\n| --- | ---: |\n| Lease | |\n| Build-out | |\n| Fixtures | |\n| Inventory | |\n"),
               dict(id=runbook, parent=main_id, title="Opening day runbook", body="1. Open the doors at 9:00\n2. Ribbon at 10:00\n3. Ride leaves at 11:00\n\n- [ ] Float in both tills\n- [ ] Extra mechanics on the stands\n")],
        automations=[dict(name="Blocked work is flagged", rule={"when": {"on": "status", "value": st_ids[3]}, "then": [{"do": "add_label", "value": L["blocked"]}, {"do": "priority", "value": "high"}]})]),
        tasks=[sd.tpl_task(tasks_ids[i], title, status=st_ids[s], category=["backlog", "todo"][s], start=a, due=b, waits=[tasks_ids[x] for x in waits], estimate=est,
                           values={f_phase: sd.slug_of(ph)}, priority="high" if title in ("Soft open", "Grand opening") else "none")
               for i, (title, s, a, b, waits, ph, est) in enumerate(tt)]), days=20)
    w.template("task", "Service ticket", dict(v=1, tasks=[sd.tpl_task(w.id(), "Service ticket", category="todo", due=3, estimate=60,
               labels=[tpl_label(w, L, "Area: Workshop", "orange"), tpl_label(w, L, "customer waiting", "amber")],
               values={service: SV["Basic tune"], lead: LEAD["Marcus Odell"], location: LOC["Millbrook"]},
               checklist=["Photo of the bike", "Write down what the customer says, in their words", "Quote before any work over $75", "Test ride", "Text the customer"],
               notes="Ticket number, bike and customer go in the fields. Promise a day only after the quote is approved.")]), days=45)
    o, o1, o2, o3 = w.id(), w.id(), w.id(), w.id()
    w.template("task", "New hire onboarding", dict(v=1, tasks=[
        sd.tpl_task(o, "Onboard a new hire", category="todo", due=30, estimate=600, labels=[tpl_label(w, L, "Area: Office", "purple")], values={lead: LEAD["Nora Ellison"]},
                    notes="Rename it with their name. The handbook is {p:Employee handbook}."),
        sd.tpl_task(o1, "Before day one", parent=o, category="todo", due=0, checklist=["Paperwork and payroll", "Keys and alarm code", "Apron and name tag", "Accounts: POS, email, Mila"]),
        sd.tpl_task(o2, "First week", parent=o, category="todo", due=7, waits=[o1], checklist=["Shadow a shift at each store", "Safety walk", "Read the handbook"]),
        sd.tpl_task(o3, "Thirty-day check-in", parent=o, category="todo", due=30, waits=[o2], estimate=30)]), days=60)
    meeting = w.id()
    w.template("page", "Weekly meeting notes", dict(v=1, tasks=[], pages=[
        dict(id=meeting, parent=None, title="Stand-up, {{today}}", body="**Attending:** \n\n## Since last week\n\n- \n\n## Blocked\n\n| What | Waiting on | Who chases it |\n| --- | --- | --- |\n| | | |\n\n## Decisions\n\n1. \n\n## Actions\n\n- [ ] \n")]), days=30)

    # The workspace's wiki.
    top = w.main_page(name="Bramblewood home", body="")
    handbook = w.page("Employee handbook", top, body=HANDBOOK, versions=[
        (HANDBOOK.split("## Pay and hours")[0], w.back("2026-03-02"), ""),
        (HANDBOOK.split("## Two stores")[0], w.back("2026-11-18"), "Nora"),
        (HANDBOOK.replace("covering shifts at the other store", "covering shifts"), w.back("2026-11-25"), "Nora")])
    w.page_thread(handbook, "Shift swaps across the two stores", [
        ("Who approves a swap between a Millbrook and an Eastgate person? Both managers, or just the one losing the shift?", w.back("2026-11-26"), "Priya"),
        ("The one losing the shift. Fewer messages, and they know their schedule.", w.back("2026-11-26"), "Theo"),
        ("Agreed. {@:Nora} can you add that sentence?", w.back("2026-11-27"), "Maya")])
    w.page_thread(handbook, "The van is for", [("Can the van go to the Saturday ride as the sag wagon? It's a store errand, sort of.", w.back("2026-11-30"), "Ava"),
                                                ("Yes, as long as it's back by 15:00 for deliveries.", w.back("2026-11-30"), "Maya")], resolved_days=w.back("2026-12-01"))
    w.page_thread(handbook, "every other Friday", [("Reminder: the Friday before Christmas is a payday, so I run it on the 23rd.", w.back("2026-12-01"), "Harold")])
    meetings = w.page("Meeting notes", top, body="Notes from the Monday opening stand-up. Make a new one from the *Weekly meeting notes* template.")
    w.page("Stand-up, November 23", meetings, body="""**Attending:** Maya, Theo, Priya, Marcus, Ruth, Jasmine

## Since last week

- Demolition done, under budget: {t:Demolition and cleanup}
- Racks ordered: {t:Order display racks and slatwall}

## Blocked

| What | Waiting on | Who chases it |
| --- | --- | --- |
| {t:Landlord: replace the rooftop HVAC unit} | Coolridge Mechanical | Theo |
| {t:Sign permit} | City design review | Jasmine |

## Actions

- [x] Theo: call Coolridge
- [x] Jasmine: ask design review what size passes
- [ ] Ruth: e-bike quotes to Maya
""")
    w.page("Stand-up, November 30", meetings, body="""**Attending:** Maya, Theo, Priya, Marcus, Ruth, Jasmine, Felix

## Since last week

- Permit issued: {t:Tenant improvement permit}
- Black Friday beat last year by 15%: {t:Black Friday weekend}

## Blocked

| What | Waiting on | Who chases it |
| --- | --- | --- |
| {t:Landlord: replace the rooftop HVAC unit} | Coolridge, now December 14 | Maya |
| {t:Sign permit} | Smaller letters, resubmitted | Jasmine |
| {t:Plumbing: workshop sink and wash bay} | Oil separator | Theo |

## Decisions

1. Shrink the sign rather than ask for a variance.
2. Owen stays on the Millbrook bench until the rush ends.

## Actions

- [ ] Maya: call the landlord about the HVAC
- [ ] Ruth: e-bike order to Maya for approval: {t:Opening inventory order}
- [ ] Felix: fix {t:Bug: the cart drops the e-bike battery add-on} before the weekend
""")
    # Eastgate's wiki.
    emain = w.main_page(eg, name="Eastgate opening", body="")
    rb = w.page("Opening runbook", emain, project=eg, body="")
    w.page("Vendor contacts", emain, project=eg, body="""| Who | What | Contact |
| --- | --- | --- |
| Ironbridge Construction | General contractor | Dale Mercer, site lead |
| Coolridge Mechanical | Rooftop HVAC (landlord's) | Through the landlord |
| Summit Floors | Sales floor and workshop | Office, weekdays |
| Brightway Signs | Storefront sign | Kim, project manager |
| Rackline Store Fixtures | Slatwall and racks | Account 44-1180 |
| Keystone Security | Cameras and alarm | Install desk |

> [!WARNING]
> Phone numbers and door codes live in the office binder, not in the wiki.
""")
    # The online store's wiki.
    smain = w.main_page(web, name="Online store wiki", body="Where the new store's work is written down. Start with {p:Store relaunch tech notes}.")
    tech = w.page("Store relaunch tech notes", smain, project=web, body=TECH_NOTES, versions=[
        (TECH_NOTES.split("## Inventory sync")[0], w.back("2026-09-18"), "Felix"),
        (TECH_NOTES.split("## Deploying")[0], w.back("2026-10-20"), "Felix")])
    w.page_thread(tech, "every 5 minutes", [("Can it be every minute in the last week before launch? We'll be moving a lot of stock between stores.", w.back("2026-11-20"), "Ruth"),
                                            ("Yes. It's one line in deploy.yaml. I'll change it on January 11.", w.back("2026-11-21"), "Felix")])
    w.page_thread(tech, "Held stock", [("Does held stock include bikes on the workshop floor waiting for pickup? Those aren't for sale.", w.back("2026-12-01"), "Theo")])
    # The workshop's wiki.
    kmain = w.main_page(shop, name="Workshop wiki", body="How the bench works. The standards are in {p:Workshop standards}.")
    standards = w.page("Workshop standards", kmain, project=shop, body="")
    # Marketing's wiki.
    mmain = w.main_page(mkt, name="Marketing wiki", body="")
    brand = w.page("Brand guide", mmain, project=mkt, body="")
    # Hiring's wiki.
    hmain = w.main_page(hire, name="Hiring wiki", body="""## How we hire

1. Phone screen: twenty minutes, mostly listening.
2. A paid trial day on the bench or the floor.
3. Two references.
4. An offer within two days of the trial.

> We hire for patience. Bikes can be taught.

See {p:Employee handbook} for everything after the offer.
""")
    del hmain, tech

    # Pictures and the pages that show them.
    store_img = w.picture(emain, "eastgate-storefront.jpg", sp.media("storefront.jpg"), 75, "center", "The architect's rendering of 1180 Eastgate Avenue")
    plan_img = w.picture(emain, "eastgate-floor-plan.svg", eastgate_plan_svg(), 75, "center", "Floor plan: sales floor in front, workshop behind the roll-up door")
    w.set_body(emain, f"""Our second store: **4,200 square feet** at 1180 Eastgate Avenue, with a full workshop.

{store_img}

<!-- mila:columns 1:1 -->

### Dates

- Keys: November 1
- {{t:Soft open: friends and family}}: February 20
- {{t:Grand opening weekend}}: March 6 and 7

<!-- mila:column -->

### People

- Project: Theo
- Store: Priya
- Workshop: Marcus, then the two new mechanics
- Money: Harold

<!-- mila:end -->

## Progress

<!-- mila:report {report} burnup -->
{w.ref(report, "Eastgate progress")}

## The plan

```mermaid
flowchart TB
  accTitle: Eastgate, from lease to opening
  Lease --> Permits --> Build[Build-out] --> Fixtures --> Open[Soft open]
  Lease --> Hiring --> Training --> Open
  Fixtures --> Inventory --> Open
  Open --> Grand[Grand opening]
```

The timeline view has every task: {w.ref(timeline, "Eastgate opening plan")}.

## Budget

<!-- mila:view {table} table -->
{w.ref(table, "Eastgate budget")}

<mark data-color="yellow">Watch these:</mark> the inventory order (still to approve the e-bikes) and the plumbing, which is over because of the oil separator.

## Floor plan

{plan_img}

See the {{p:Opening runbook}} for the days around the soft open, and {{p:Vendor contacts}}.
""")
    w.set_body(rb, """The two weeks before the soft open, day by day. Owner of each line in **bold**.

## Week of February 8

| Day | What | Who |
| --- | --- | --- |
| Mon | Team training starts: {t:Train the Eastgate team} | **Priya** |
| Tue | POS test sales, both registers | **Felix** |
| Wed | Workshop dry run: five tune-ups on staff bikes | **Marcus** |
| Thu | Certificate of occupancy walkthrough: {t:Certificate of occupancy} | **Theo** |
| Fri | Merchandising day | **Ruth**, **Ava** |

## Week of February 15

1. Receive the last deliveries.
2. Clean everything twice.
3. Friday: walk the store as a customer would, from the parking lot.

<details>
<summary>If the certificate of occupancy is late</summary>

- Soft open moves; the grand opening does not.
- Tell the friends-and-family list by email the same day.
- Use the week for extra training at Millbrook.

</details>

## Opening morning checklist

- [ ] Float in both tills
- [ ] Music on, lights on, door unlocked at 9:00
- [ ] Workshop intake sheet at the counter
- [ ] Coffee for the first fifty
- [ ] Someone on the phone at Millbrook for questions
""")
    wheel_img = w.picture(standards, "truing-stand.png", sp.wheel_frame(0.6, 480, 360).png(), 50, "right", "The truing stand: caliper on the right, a millimeter from the rim")
    w.set_body(standards, f"""Every bike leaves the bench the same way, whoever worked on it.

{wheel_img}

## Basic tune

1. Wash the drivetrain.
2. True both wheels to within **1 mm**.
3. Adjust brakes and gears.
4. Torque every bolt to spec (table below).
5. Test ride around the block.

## Torque specs

| Part | Nm | Notes |
| --- | ---: | --- |
| Stem faceplate | 5 | in a cross pattern |
| Seatpost clamp, carbon | 5 | with carbon paste |
| Brake rotor bolts | 6 | thread lock |
| Crank arms | 40 | |
| Cassette lockring | 40 | |
| Pedals | 35 | grease the threads |

<details>
<summary>E-bikes: before you touch anything</summary>

- Take the battery out and put it on the shelf by the door, not on the bench.
- Never pressure-wash the motor.
- Error codes: look them up on the maker's dealer site, then write them on the ticket.

</details>

## Fitting

| Rider height | Road frame | Gravel frame |
| --- | --- | --- |
| 5 ft 2 in to 5 ft 6 in | 50 to 52 | 50 |
| 5 ft 6 in to 5 ft 10 in | 54 | 52 to 54 |
| 5 ft 10 in to 6 ft 1 in | 56 | 56 |
| 6 ft 1 in to 6 ft 4 in | 58 | 58 |

The video of the truing stand is in the Files tab. Tickets go in from the *Service ticket* template.
""")
    w.page_thread(standards, "within **1 mm**".replace("**", ""), [("For e-bike rims I'd say half a millimeter. The disc brakes rub otherwise.", w.back("2026-11-19"), "Lena"),
                                                                    ("Fair. Change it for e-bikes only.", w.back("2026-11-20"), "Marcus")])
    shot = w.picture(brand, "product-trailhead-29.webp", sp.product_shot().webp(), 75, "center", "Product photos: white background, bike facing right, both wheels in")
    w.set_body(brand, f"""How Bramblewood looks and sounds, in print, online and on the radio.

## Voice

- Plain words. *Bike*, not *machine*.
- Friendly, never cute.
- Always say what it costs.

> We fix bikes for people who ride them. That's the whole brand.

## Colors

| Name | Use | Hex |
| --- | --- | --- |
| Bramble green | Logo, headings | #2f5d50 |
| Oat | Backgrounds | #f6f1e7 |
| Rust | One accent per page | #b8562f |

## Photos

{shot}

<!-- mila:columns -->

**Do**

- Natural light
- Real riders, real mud
- The price in the caption

<!-- mila:column -->

**Don't**

- Stock photos
- More than one bike in a product photo
- Filters

<!-- mila:end -->

The logo files are in Workspace Files, Brand.
""")
    w.set_body(mmain, f"""What's going out, and when. This season is about two things: the {{t:Spring catalog: layout and copy}} and the grand opening.

<!-- mila:view {board} list -->
{w.ref(board, "This week by area")}

See the {{p:Brand guide}} before making anything new.
""")
    w.set_body(top, f"""<!-- mila:page font=source-serif -->

**Bramblewood Cycles.** Bikes, repairs and rides in Millbrook since 2014, and in Eastgate from February.

<!-- mila:columns 2:1 -->

### Right now

1. Open Eastgate on time: {{p:Eastgate opening}}
2. Relaunch the online store January 18: {{t:Launch the new online store}}
3. Hire six people: {{t:Hire two mechanics for Eastgate}}, {{t:Hire three sales associates}}

<!-- mila:column -->

> [!TIP]
> New here? Start with the {{p:Employee handbook}}, then {{p:Workshop standards}} if you're on the bench.

<!-- mila:end -->

## This week, by area

<!-- mila:view {board} board -->
{w.ref(board, "This week by area")}

## Who does what

| Person | Role |
| --- | --- |
""" + "".join(f"| {n} | {r} |\n" for n, _, r in STAFF) + """
## Notes

- {p:Meeting notes} from the Monday stand-up
- {p:Store relaunch tech notes}
- {p:Brand guide}
""")

    # Files.
    company = w.folder("Company", days=w.back("2026-01-10"))
    brandf = w.folder("Brand", days=w.back("2026-01-10"))
    finance = w.folder("Finance", days=w.back("2026-08-01"))
    hb = w.stored_file("Employee handbook 2026.pdf", "application/pdf", [(handbook_pdf(), w.back("2026-03-02"), "Nora")], folder=company)
    w.link_file(hb, page=handbook)
    w.stored_file("Benefits summary.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", [(benefits_docx(), w.back("2026-10-30"), "Nora")], folder=company)
    w.stored_file("Holiday hours.txt", "text/plain", [(HOLIDAY_HOURS.encode(), w.back("2026-11-20"), "Theo")], folder=company)
    w.stored_file("Bramblewood logo.svg", "image/svg+xml", [(sp.svg_logo("Bramblewood Cycles", "BIKES  REPAIRS  RIDES"), w.back("2026-01-10"), "Jasmine")], folder=brandf)
    w.stored_file("Brand colors.md", "text/markdown", [(BRAND_MD.encode(), w.back("2026-02-10"), "Jasmine")], folder=brandf)
    w.stored_file("Product shot, Trailhead 29.webp", "image/webp", [(sp.product_shot((40, 120, 200)).webp(), w.back("2026-11-12"), "Ava")], folder=brandf)
    w.stored_file("Sign proof, smaller letters.png", "image/png", [(sign_proof().png(), w.back("2026-11-25"), "Jasmine")], folder=brandf)
    budget_file = w.stored_file("2027 budget.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", [(shop_budget_xlsx(), w.back("2026-11-30"), "Harold")], folder=finance)
    w.stored_file("Price list.csv", "text/csv", [(PRICE_CSV.encode(), w.back("2026-10-01"), "Ruth")], folder=finance)
    # Eastgate's files.
    leasef = w.folder("Lease", project=eg, days=w.back("2026-09-08"))
    plans = w.folder("Plans", project=eg, days=w.back("2026-10-05"))
    lease_file = w.stored_file("Eastgate lease.pdf", "application/pdf", [(lease_pdf(1), w.back("2026-09-15"), None), (lease_pdf(2), w.back("2026-09-18"), "Nora"),
                                                                        (lease_pdf(3), w.back("2026-09-29"), "Theo")], project=eg, folder=leasef)
    w.link_file(lease_file, task=lease)
    w.link_file(lease_file, task=signed)
    fp = w.stored_file("Eastgate floor plan.svg", "image/svg+xml", [(eastgate_plan_svg(), w.back("2026-10-05"), "Theo")], project=eg, folder=plans)
    w.link_file(fp, task=floor)
    w.stored_file("Storefront rendering.jpg", "image/jpeg", [(sp.media("storefront.jpg"), w.back("2026-10-05"), "Theo")], project=eg, folder=plans)
    sched = w.stored_file("Build-out schedule.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", [(buildout_xlsx(), w.back("2026-11-30"), "Theo")], project=eg, folder=plans)
    w.link_file(sched, page=emain)
    w.link_file(budget_file, page=emain)
    deck = w.stored_file("Opening plan for the bank.pptx", "application/vnd.openxmlformats-officedocument.presentationml.presentation", [(bank_deck(), w.back("2026-09-20"), None)], project=eg)
    w.link_file(deck, task=w.task_names["Equipment loan for Eastgate"])
    w.stored_file("Contractor bids.csv", "text/csv", [(BIDS_CSV.encode(), w.back("2026-10-12"), "Theo")], project=eg)
    # The online store's files.
    code = w.folder("Code", project=web, days=w.back("2026-09-20"))
    gofile = w.stored_file("inventory_sync.go", "text/x-go", [(INVENTORY_GO.encode(), w.back("2026-10-14"), "Felix")], project=web, folder=code)
    w.link_file(gofile, task=importer)
    js = w.stored_file("size-finder.js", "text/javascript", [(SIZE_JS.encode(), w.back("2026-11-28"), "Felix")], project=web, folder=code)
    w.link_file(js, task=w.task_names["Size finder widget"])
    w.stored_file("import_products.py", "text/x-python", [(IMPORT_PY.encode(), w.back("2026-10-02"), "Felix")], project=web, folder=code)
    w.stored_file("products.json", "application/json", [(PRODUCTS_JSON.encode(), w.back("2026-10-16"), "Felix")], project=web, folder=code)
    w.stored_file("deploy.yaml", "application/yaml", [(DEPLOY_YAML.replace("every: 1m", "every: 5m").encode(), w.back("2026-10-20"), "Felix")], project=web, folder=code)
    readme = w.stored_file("README.md", "text/markdown", [(STORE_README.encode(), w.back("2026-10-20"), "Felix")], project=web)
    w.link_file(readme, page=w.page_names["Store relaunch tech notes"])
    w.stored_file("Release notes.txt", "text/plain", [(RELEASE_NOTES.encode(), w.back("2026-11-20"), "Felix")], project=web)
    w.stored_file("Pickup email bug.png", "image/png", [(email_bug().png(), w.back("2026-12-02"), "Theo")], project=web)
    # Marketing's files.
    jingle = w.stored_file("Radio spot, grand opening.mp3", "audio/mpeg", [(sp.media("jingle.mp3")[: len(sp.media("jingle.mp3")) * 2 // 3], w.back("2026-11-20"), "Jasmine"),
                                                                             (sp.media("jingle.mp3"), w.back("2026-11-30"), "Jasmine")], project=mkt)
    w.link_file(jingle, task=radio)
    brief = w.stored_file("Spring catalog brief.docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document", [(catalog_brief(), w.back("2026-11-20"), "Jasmine")], project=mkt)
    w.link_file(brief, task=picks)
    w.stored_file("Black Friday results.svg", "image/svg+xml", [(sp.svg_bars("Black Friday weekend, this year and last", ["Store", "Online", "Service"],
                                                                              [("2025", [41900, 12300, 6100], "#a0b4c8"), ("2026", [48200, 17600, 8600], "#2f5d50")], "$"), w.back("2026-11-30"), "Ava")], project=mkt)
    w.link_file(w.file_names["Black Friday results.svg"], task=bf)
    w.stored_file("Catalog cover.png", "image/png", [(catalog_cover().png(), w.back("2026-11-25"), "Jasmine")], project=mkt)
    # The workshop's files.
    video = w.stored_file("Wheel truing at the stand.webm", "video/webm", [(sp.media("wheel.webm"), w.back("2026-11-05"), "Marcus")], project=shop)
    w.link_file(video, page=standards)
    w.stored_file("Service price list.pdf", "application/pdf", [(service_pdf(), w.back("2026-10-01"), "Marcus")], project=shop)
    w.stored_file("Torque specs.csv", "text/csv", [(TORQUE_CSV.encode(), w.back("2026-09-01"), "Marcus")], project=shop)
    return w


HANDBOOK = """Welcome to Bramblewood. This is how we work together, in both stores. Questions go to Nora.

## Our promises

1. Every customer leaves knowing what their bike needs, even if they buy nothing.
2. We say what it costs **before** we do the work.
3. We ride. Staff get 30% off and a shop ride every Saturday.

## Pay and hours

- Paid every other Friday by direct deposit.
- Shifts are posted two weeks ahead. Swap with anyone trained for the role, and tell your manager.
- Overtime only when your manager asks for it.

| Role | Starting pay | Review |
| --- | ---: | --- |
| Sales associate | $19 an hour | at 90 days |
| Mechanic | $24 an hour | at 90 days |
| Seasonal mechanic | $22 an hour | end of season |

## Two stores

From February we are two stores. You belong to one, but you may be asked to cover shifts at the other store.

- Shift swaps across the two stores are approved by the manager of the store losing the shift.
- Mileage between stores is paid at the federal rate.
- The van is for deliveries and store errands. Book it on the calendar.

<details>
<summary>Time off</summary>

Ask two weeks ahead, four in March to June. Nobody takes the week of a grand opening off. (Sorry.)

</details>

<details>
<summary>Safety</summary>

- Eye protection on the bench, always.
- E-bike batteries are charged in the fireproof cabinet only.
- Report every cut, however small. The first aid kit is by the workshop sink.

</details>

> [!IMPORTANT]
> If a customer is hurt in the store, call for help first, then the manager on duty.

## Checklist for your first week

- [ ] Paperwork with Nora
- [ ] Safety walk
- [ ] Shadow a shift at each store
- [ ] Ride the Saturday shop ride
"""

TECH_NOTES = """The new store, for whoever works on it next. Felix keeps this up to date.

## Why this stack

| Choice | Why |
| --- | --- |
| Open source cart, our own server | No fee per order, and our data stays ours |
| Postgres | The POS already exports to it |
| A small Go service for stock | The cart can't see two stores' stock on its own |

## How an order finds its store

```mermaid
sequenceDiagram
  accTitle: In-store pickup
  Customer->>Store site: Checkout, pickup at Millbrook
  Store site->>Stock service: Can Millbrook hold 1 x SKU 4410?
  Stock service->>POS: On hand and held, Millbrook
  POS-->>Stock service: 3 on hand, 1 held
  Stock service-->>Store site: Yes, hold it
  Store site-->>Customer: Ready tomorrow at 10:00
```

## Inventory sync

The stock service reads both stores' POS every 5 minutes and keeps one table:

```sql
CREATE TABLE stock (
  sku        text NOT NULL,
  store      text NOT NULL CHECK (store IN ('millbrook', 'eastgate')),
  on_hand    integer NOT NULL,
  held       integer NOT NULL DEFAULT 0,
  updated_at timestamptz NOT NULL,
  PRIMARY KEY (sku, store)
);
```

Held stock is what's promised to a pickup but not yet collected. Available is `on_hand - held`.

```go
// Available is what a store can still promise.
func (s Stock) Available() int {
	if s.Held > s.OnHand {
		return 0
	}
	return s.OnHand - s.Held
}
```

## Products as the store reads them

```json
{
  "sku": "4410",
  "name": "Trailhead 29, medium",
  "price": 1249.00,
  "sizes": ["S", "M", "L"],
  "addOns": ["9921"]
}
```

## Deploying

```yaml
service: stock
schedule:
  sync:
    every: 5m
env:
  STORES: millbrook,eastgate
```

<details>
<summary>Runbook: the sync stops</summary>

1. Check the service's health page.
2. If the POS export is late, the sync catches up by itself.
3. If it's been more than an hour, restart the service and tell Theo.

</details>

> [!CAUTION]
> Never edit the `stock` table by hand during store hours.
"""

HOLIDAY_HOURS = """Holiday hours, both stores
==========================

Dec 24   9:00 to 14:00
Dec 25   closed
Dec 26   10:00 to 17:00
Dec 31   9:00 to 15:00
Jan 1    closed

The workshop takes no new tickets after Dec 20 until Dec 28.
"""

BRAND_MD = """# Brand colors

| Name | Hex | Use |
| --- | --- | --- |
| Bramble green | `#2f5d50` | Logo, headings |
| Oat | `#f6f1e7` | Backgrounds |
| Rust | `#b8562f` | One accent per page |

## Type

- Headings: a serif, bold
- Body: a plain sans serif

*Never* stretch the logo.
"""

PRICE_CSV = """sku,name,category,price,millbrook,eastgate
4410,Trailhead 29 medium,Mountain,1249.00,3,0
4411,Trailhead 29 large,Mountain,1249.00,2,0
5120,Ridgeline gravel 54,Gravel,1899.00,4,0
5121,Ridgeline gravel 56,Gravel,1899.00,2,0
6100,City commuter 3-speed,City,649.00,6,0
7020,Kids 20 inch,Kids,329.00,5,0
8800,E-cargo longtail,E-bike,4299.00,1,0
9921,Spare battery 500Wh,Parts,689.00,4,0
9050,Floor pump,Accessories,59.00,12,0
9060,Helmet medium,Accessories,89.00,9,0
"""

BIDS_CSV = """trade,company,bid,start,weeks,chosen
General contractor,Ironbridge Construction,98400,2026-11-02,10,yes
General contractor,Northlake Builders,112000,2026-11-16,12,no
Flooring,Summit Floors,18000,2026-12-14,2,yes
Flooring,Grainline Flooring,21500,2027-01-04,2,no
Signage,Brightway Signs,11000,2027-01-11,1,yes
Security,Keystone Security,4200,2027-01-20,1,yes
"""

TORQUE_CSV = """part,nm,notes
Stem faceplate,5,cross pattern
Seatpost clamp (carbon),5,carbon paste
Brake rotor bolts,6,thread lock
Crank arms,40,
Cassette lockring,40,
Pedals,35,grease the threads
Thru axle,12,
"""

INVENTORY_GO = '''// Package stock keeps both stores' stock in one table, read from each
// store's POS export, so the online store can promise a pickup.
package stock

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Stock is one SKU at one store.
type Stock struct {
	SKU     string
	Store   string
	OnHand  int
	Held    int
	Updated time.Time
}

// Available is what a store can still promise.
func (s Stock) Available() int {
	if s.Held > s.OnHand {
		return 0
	}
	return s.OnHand - s.Held
}

// Sync writes one store's counts from its POS export.
func Sync(ctx context.Context, db *sql.DB, store string, counts map[string]int) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for sku, n := range counts {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO stock (sku, store, on_hand, updated_at) VALUES ($1, $2, $3, now())
			ON CONFLICT (sku, store) DO UPDATE SET on_hand = $3, updated_at = now()`, sku, store, n)
		if err != nil {
			return fmt.Errorf("sku %s: %w", sku, err)
		}
	}
	return tx.Commit()
}

// Hold promises qty of a SKU at a store to a pickup, if it has them.
func Hold(ctx context.Context, db *sql.DB, store, sku string, qty int) (bool, error) {
	res, err := db.ExecContext(ctx, `
		UPDATE stock SET held = held + $3
		WHERE store = $1 AND sku = $2 AND on_hand - held >= $3`, store, sku, qty)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}
'''

SIZE_JS = '''// Size finder: suggests a frame size from the rider's height.
// The table comes from the wiki's Workshop standards, Fitting.
const SIZES = {
  road: [[62, 66, "50-52"], [66, 70, "54"], [70, 73, "56"], [73, 76, "58"]],
  gravel: [[62, 66, "50"], [66, 70, "52-54"], [70, 73, "56"], [73, 76, "58"]],
};

export function suggest(kind, heightInches) {
  const rows = SIZES[kind];
  if (!rows) throw new Error(`no sizes for ${kind}`);
  const row = rows.find(([lo, hi]) => heightInches >= lo && heightInches < hi);
  return row ? row[2] : "Come in for a fitting";
}

export function mount(el) {
  const form = el.querySelector("form");
  form.addEventListener("submit", (e) => {
    e.preventDefault();
    const feet = Number(form.feet.value);
    const inches = Number(form.inches.value);
    const size = suggest(form.kind.value, feet * 12 + inches);
    el.querySelector("output").textContent = size;
  });
}
'''

IMPORT_PY = '''"""Turns the POS product export into the store's product file.

    python import_products.py pos-export.csv > products.json
"""
import csv
import json
import sys


def product(row):
    return {
        "sku": row["sku"],
        "name": row["name"],
        "price": round(float(row["price"]), 2),
        "category": row["category"].lower(),
        "sizes": [s for s in row.get("sizes", "").split("|") if s],
    }


def main(path):
    with open(path, newline="") as f:
        rows = [product(r) for r in csv.DictReader(f) if r["web"] == "yes"]
    json.dump(rows, sys.stdout, indent=2)


if __name__ == "__main__":
    main(sys.argv[1])
'''

PRODUCTS_JSON = """[
  {
    "sku": "4410",
    "name": "Trailhead 29, medium",
    "price": 1249.0,
    "category": "mountain",
    "sizes": ["S", "M", "L"],
    "addOns": []
  },
  {
    "sku": "8800",
    "name": "E-cargo longtail",
    "price": 4299.0,
    "category": "e-bike",
    "sizes": ["One size"],
    "addOns": ["9921"]
  },
  {
    "sku": "9921",
    "name": "Spare battery 500Wh",
    "price": 689.0,
    "category": "parts",
    "sizes": [],
    "addOns": []
  }
]
"""

DEPLOY_YAML = """# The stock service, as the server runs it.
service: stock
image: registry.example.com/bramblewood/stock:1.4.2
schedule:
  sync:
    every: 1m
env:
  STORES: millbrook,eastgate
  DATABASE_URL: from-secret
health:
  path: /healthz
  every: 30s
"""

STORE_README = """# Bramblewood online store

The store site, the stock service and the product import.

## Running it

```sh
make dev        # the site on :3000 and the stock service on :8081
make test
```

## Layout

| Folder | What |
| --- | --- |
| `site/` | The store pages |
| `stock/` | The Go stock service |
| `import/` | The POS product import |

See the wiki page *Store relaunch tech notes* for how pickup works.
"""

RELEASE_NOTES = """Release notes
=============

1.4.2  Nov 20  Load test fixes: cache warm-up, connection pool to 40.
1.4.0  Nov 2   Pickup at Millbrook (Eastgate when it opens).
1.3.0  Oct 16  Products come from the POS import.
1.2.0  Oct 1   Stock service reads both stores.
1.0.0  Sep 28  The new site, beside the old one.
"""


def sign_proof():
    c = sp.Canvas(560, 200, (246, 241, 231))
    c.rect(20, 40, 520, 120, (47, 93, 80))
    for i, x in enumerate(range(60, 500, 36)):
        c.rect(x, 78, 26, 44, (246, 241, 231) if i % 5 else (184, 86, 47))
    c.rect(20, 172, 520, 4, (184, 86, 47))
    return c


def email_bug():
    c = sp.Canvas(520, 300, (238, 240, 244))
    c.rect(40, 30, 440, 240, (255, 255, 255))
    c.rect(40, 30, 440, 40, (47, 93, 80))
    for y, w_ in [(96, 300), (120, 360), (144, 240)]:
        c.rect(64, y, w_, 10, (200, 204, 212))
    c.rect(60, 176, 400, 40, (255, 236, 236))
    c.rect(72, 190, 220, 12, (200, 60, 60))
    c.ring(182, 196, 54, 4, (220, 40, 40))
    return c


def catalog_cover():
    c = sp.Canvas(480, 640, (246, 241, 231))
    c.rect(0, 0, 480, 140, (47, 93, 80))
    c.rect(40, 50, 260, 26, (246, 241, 231))
    c.rect(40, 90, 160, 12, (200, 214, 206))
    c.gradient(0, 140, 480, 360, (214, 232, 240), (246, 241, 231))
    c.polygon([(0, 420), (140, 300), (260, 380), (360, 290), (480, 380), (480, 500), (0, 500)], (120, 160, 120))
    sp.bike(c, 120, 470, 0.95, (184, 86, 47))
    c.rect(0, 560, 480, 80, (184, 86, 47))
    c.rect(40, 590, 200, 18, (246, 241, 231))
    return c


def eastgate_plan_svg() -> bytes:
    return sp.svg_floor_plan("1180 Eastgate Avenue, 4,200 sq ft", [
        ("Sales floor|2,400 sq ft", 40, 60, 360, 220, "#eef3ea"),
        ("Fitting", 400, 60, 120, 100, "#f4efe4"),
        ("Counter", 400, 160, 120, 120, "#e8eef4"),
        ("Workshop|1,100 sq ft", 40, 280, 300, 100, "#f6e9dc"),
        ("Wash bay", 340, 280, 90, 100, "#dfeaf0"),
        ("Stock|room", 430, 280, 90, 100, "#efe6d6"),
        ("Office", 520, 60, 80, 120, "#f1eef7"),
        ("Staff", 520, 180, 80, 100, "#f7f6f2"),
        ("Roll-up|door", 520, 280, 80, 100, "#e4e4e8")],
        notes=["Roll-up door opens onto the shared lot: deliveries and workshop drop-off.", "Customer entrance on Eastgate Avenue, left of the counter."])


def lease_pdf(version: int) -> bytes:
    p = sf.Pdf(f"Eastgate lease, version {version}", f"1180 Eastgate Avenue lease, v{version}")
    p.banner("Commercial lease: 1180 Eastgate Avenue", f"Eastgate Commons LLC and Bramblewood Cycles. Version {version}{', for signature' if version == 3 else ', draft'}", (47, 93, 80))
    terms = {1: ("Ten years", "Two months", "Tenant"), 2: ("Five years, one renewal", "Four months (asked)", "Landlord (asked)"),
             3: ("Five years, one five-year renewal", "Three months", "Landlord, before build-out")}[version]
    p.heading("1. Premises and term")
    p.table([["Term", "Agreed"], ["Premises", "1180 Eastgate Avenue, 4,200 sq ft, with use of the shared lot"], ["Term", terms[0]],
             ["Base rent", "$6,900 a month, 3% a year"], ["Free rent for build-out", terms[1]], ["Rooftop HVAC replacement", terms[2]]], [0.35, 0.65])
    p.heading("2. Use")
    p.para("Retail sale and repair of bicycles and accessories, including a workshop with a wash bay, and events in the shared lot with the landlord's notice.")
    p.heading("3. Improvements")
    p.para("Tenant may make the improvements shown in the attached plan at its own cost, with the landlord's approval, which is not to be unreasonably withheld. "
           "Landlord delivers the roof, structure and HVAC in good working order.")
    if version >= 2:
        p.para("Notes on this version: insurance clauses changed to name the landlord on the tenant's umbrella policy (N. Ellison).", font="F3")
    p.new_page()
    p.heading("4. Insurance")
    p.para("Tenant carries general liability of at least $2,000,000 and names the landlord as additional insured.")
    p.heading("5. Signatures")
    p.para("Signed October 2, 2026." if version == 3 else "Draft. Not for signature.", font="F3" if version < 3 else "F1")
    return p.write()


def handbook_pdf() -> bytes:
    p = sf.Pdf("Bramblewood employee handbook 2026", "Bramblewood Cycles employee handbook, 2026")
    p.banner("Employee handbook", "Bramblewood Cycles, 2026 edition", (47, 93, 80))
    for line in HANDBOOK.split("\n\n"):
        line = line.strip()
        if not line or line.startswith("<") or line.startswith("|") or line.startswith(">"):
            continue
        if line.startswith("## "):
            p.heading(line[3:], 14)
        elif line.startswith(("1.", "- ")):
            p.bullets([x[2:].strip().replace("**", "").replace("[ ] ", "") for x in line.split("\n")], numbered=line.startswith("1."))
        else:
            p.para(line.replace("**", ""))
    p.heading("Starting pay", 14)
    p.table([["Role", "Starting pay", "Review"], ["Sales associate", "$19 an hour", "at 90 days"], ["Mechanic", "$24 an hour", "at 90 days"], ["Seasonal mechanic", "$22 an hour", "end of season"]], [0.4, 0.3, 0.3])
    return p.write()


def service_pdf() -> bytes:
    p = sf.Pdf("Service price list", "Bramblewood Cycles workshop")
    p.banner("Workshop price list", "Both stores, from November 2026", (184, 86, 47))
    p.table([["Service", "Price", "Usually takes"], ["Flat fix", "$15 plus tube", "While you wait"], ["Basic tune", "$85", "2 days"], ["Wheel true", "$30 a wheel", "1 day"],
             ["Full overhaul", "$260 plus parts", "5 days"], ["E-bike diagnosis", "$95", "2 days"], ["Bike fit", "$150", "By appointment"]], [0.4, 0.3, 0.3])
    p.para("Prices include a test ride. We quote before any work over $75, and never do work you haven't approved.")
    return p.write()


def benefits_docx() -> bytes:
    return sf.docx("Benefits summary", "Nora Ellison", [
        ("title", "Benefits at Bramblewood"),
        ("p", ["For everyone working ", ("20 hours a week or more", "b"), ", from the first of the month after you start."]),
        ("h1", "What you get"),
        ("table", [["Benefit", "What it is", "You pay"], ["Health", "Plan through Granite Shield", "$45 a month"], ["Dental", "Two cleanings a year", "$0"],
                   ["Time off", "Ten days, plus your birthday", "$0"], ["Staff discount", "30% off bikes, 40% off parts", "$0"], ["Ride gear", "$200 a year", "$0"]]),
        ("h1", "How to sign up"),
        ("number", "Fill in the form Nora gives you in your first week."),
        ("number", "Choose who's covered."),
        ("number", "Bring it back within 30 days."),
        ("h2", "Questions"),
        ("p", "Ask Nora, or read the handbook's Pay and hours section."),
        ("quote", "Changes to benefits are announced at least 30 days ahead."),
    ])


def catalog_brief() -> bytes:
    return sf.docx("Spring catalog brief", "Jasmine Cole", [
        ("title", "Spring catalog 2027: brief"),
        ("h1", "What it's for"),
        ("p", ["Forty bikes and the gear that goes with them, for ", ("both stores", "b"), " and the new online store. It's also the first thing that tells people Eastgate is open."]),
        ("h1", "What's in it"),
        ("bullet", "Forty bikes: road, gravel, mountain, city, kids and e-bikes."),
        ("bullet", "Service menu and prices, same as the workshop's list."),
        ("bullet", "The grand opening ride, March 7."),
        ("h1", "Schedule"),
        ("table", [["Step", "When", "Who"], ["Pick the bikes", "Dec 7 to 18", "Ruth"], ["Photo shoot", "Jan 9 and 10", "Jasmine"], ["Layout and copy", "Jan 11 to 29", "Jasmine"], ["Print", "Feb 1 to 12", "Lakeshore Printing"]]),
        ("h1", "Budget"),
        ("p", [("$11,000", "b"), ": $3,200 for photos, $7,800 to print 5,000."]),
    ])


def shop_budget_xlsx() -> bytes:
    N, F = sf.N, sf.F
    lines = [("Bike sales", 820000, 310000, 240000), ("Parts and accessories", 210000, 80000, 95000), ("Service", 165000, 60000, 0), ("Events", 12000, 4000, 0)]
    summary = [["Line", "Millbrook", "Eastgate", "Online", "Total"]]
    for i, (name, a, b, c) in enumerate(lines, 2):
        summary.append([name, N(a, "money"), N(b, "money"), N(c, "money"), F(f"SUM(B{i}:D{i})", a + b + c, "money")])
    n = len(lines) + 1
    tot = [sum(x[k] for x in lines) for k in (1, 2, 3)]
    summary.append(["Revenue", F(f"SUM(B2:B{n})", tot[0], "money"), F(f"SUM(C2:C{n})", tot[1], "money"), F(f"SUM(D2:D{n})", tot[2], "money"), F(f"SUM(E2:E{n})", sum(tot), "money")])
    costs = [["Cost", "Monthly", "Months", "Year"]]
    items = [("Millbrook rent", 5400, 12), ("Eastgate rent", 6900, 9), ("Payroll", 63600, 12), ("Loan payments", 2370, 12), ("Marketing", 4200, 12), ("Insurance", 980, 12)]
    for i, (name, m, k) in enumerate(items, 2):
        costs.append([name, N(m, "money"), N(k, "int"), F(f"B{i}*C{i}", m * k, "money")])
    costs.append(["Total", None, None, F(f"SUM(D2:D{len(items) + 1})", sum(m * k for _, m, k in items), "money")])
    months = [["Month", "Eastgate sales", "Eastgate costs", "Net"]]
    for i, (mo, s, c) in enumerate([("Feb", 18000, 52000), ("Mar", 64000, 58000), ("Apr", 78000, 59000), ("May", 92000, 60000), ("Jun", 96000, 60000)], 2):
        months.append([mo, N(s, "money"), N(c, "money"), F(f"B{i}-C{i}", s - c, "money")])
    return sf.xlsx("2027 budget", "Harold Nguyen", [("Summary", [24, 14, 14, 14, 14], summary), ("Costs", [20, 12, 10, 14], costs), ("Eastgate ramp", [10, 16, 16, 12], months)])


def buildout_xlsx() -> bytes:
    N, F = sf.N, sf.F
    rows = [["Work", "Start", "Finish", "Days", "Budget", "Spent", "Left"]]
    work = [("Demolition", (2026, 11, 2), (2026, 11, 13), 9000, 8600), ("Electrical", (2026, 11, 16), (2026, 12, 11), 38000, 21500),
            ("Plumbing", (2026, 11, 23), (2026, 11, 27), 14500, 9800), ("Flooring", (2026, 12, 14), (2026, 12, 23), 18000, 0),
            ("Paint", (2026, 12, 28), (2027, 1, 8), 7500, 0), ("Sign", (2027, 1, 11), (2027, 1, 15), 11000, 0), ("Benches and wash bay", (2027, 1, 18), (2027, 1, 22), 16000, 0)]
    for i, (name, a, b, bud, spent) in enumerate(work, 2):
        da, db = sf.excel_day(*a), sf.excel_day(*b)
        rows.append([name, N(da, "date"), N(db, "date"), F(f"C{i}-B{i}+1", db - da + 1, "int"), N(bud, "money"), N(spent, "money"), F(f"E{i}-F{i}", bud - spent, "money")])
    n = len(work) + 1
    rows.append(["Total", None, None, None, F(f"SUM(E2:E{n})", sum(x[3] for x in work), "money"), F(f"SUM(F2:F{n})", sum(x[4] for x in work), "money"),
                 F(f"SUM(G2:G{n})", sum(x[3] - x[4] for x in work), "money")])
    return sf.xlsx("Build-out schedule", "Theo Barrett", [("Schedule", [24, 12, 12, 8, 12, 12, 12], rows)])


def bank_deck() -> bytes:
    return sf.pptx("Opening plan for the bank", "Maya Lindqvist", [
        ("Bramblewood Cycles: Eastgate", ["A second store and workshop", "Loan request, September 2026"]),
        ("Where we are", ["Millbrook since 2014: $1.2M in sales last year", "Workshop booked two weeks out in season", "Online store relaunching in January"]),
        ("The new store", ["4,200 sq ft at 1180 Eastgate Avenue", "Full workshop with a wash bay", "Opens February 2027"]),
        ("The money", ["Build-out and fixtures: $190,000", "Opening inventory: $140,000", "Loan asked: $120,000 over five years"]),
        ("When it pays back", ["Break-even month: March 2027", "Loan repaid early by 2030 if sales match Millbrook's first years"]),
    ], accent="2F5D50")


# Files' contents.

HOUSE_NOTES = """House notes
===========

Wi-Fi: OkaforHouse / the password is on the fridge, not here.
Guest network: OkaforGuest

Water shutoff: basement, behind the furnace, blue handle.
Breaker panel: garage, left wall. Kitchen circuits are 14 to 19 now.
Gas meter: side of the house by the recycling bins.

Trash: Tuesday. Recycling: every other Friday.
Snow: the plow service comes after 4 inches.
"""

GROCERIES = """# Grocery staples

Things we never want to run out of.

## Pantry

- [ ] Rice (short grain)
- [ ] Miso
- [ ] Olive oil
- [ ] Crushed tomatoes, 2 cans
- [ ] Coffee beans

## Fridge

- [ ] Eggs
- [ ] Greek yogurt
- [ ] Butter

| Store | Best for |
| --- | --- |
| Corner market | Bread, produce |
| Big store | Everything else |
"""

BUDGET_PY = '''"""Sorts a card statement into the budget's categories.

    python budget.py statement.csv
"""
import csv
import sys
from collections import defaultdict

CATEGORIES = {
    "grocer": "Groceries",
    "market": "Groceries",
    "garage": "Car",
    "fuel": "Car",
    "lumber": "House",
    "hardware": "House",
    "cinema": "Fun and travel",
}


def category(merchant: str) -> str:
    name = merchant.lower()
    for word, cat in CATEGORIES.items():
        if word in name:
            return cat
    return "Everything else"


def main(path: str) -> None:
    totals = defaultdict(float)
    with open(path, newline="") as f:
        for row in csv.DictReader(f):
            totals[category(row["merchant"])] += float(row["amount"])
    for cat, amount in sorted(totals.items(), key=lambda kv: -kv[1]):
        print(f"{cat:<16} {amount:>10,.2f}")


if __name__ == "__main__":
    main(sys.argv[1])
'''

RENAME_GO = '''// Command rename-photos renames a trip's photos by the day they were taken,
// so the folders sort in order: 2027-02-22_001.jpg and so on.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: rename-photos <folder>")
		os.Exit(2)
	}
	dir := os.Args[1]
	files, err := filepath.Glob(filepath.Join(dir, "*.jpg"))
	if err != nil {
		panic(err)
	}
	sort.Slice(files, func(i, j int) bool {
		a, _ := os.Stat(files[i])
		b, _ := os.Stat(files[j])
		return a.ModTime().Before(b.ModTime())
	})
	counts := map[string]int{}
	for _, f := range files {
		info, err := os.Stat(f)
		if err != nil {
			continue
		}
		day := info.ModTime().Format("2006-01-02")
		counts[day]++
		name := fmt.Sprintf("%s_%03d.jpg", day, counts[day])
		if err := os.Rename(f, filepath.Join(dir, name)); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}
	fmt.Printf("renamed %d photos\\n", len(files))
}
'''

PACE_JS = '''// Pace and finish time for a race distance, in the browser console.
const MILES = { "5K": 3.107, "10K": 6.214, half: 13.109, full: 26.219 };

export function pace(seconds, miles) {
  const per = seconds / miles;
  const m = Math.floor(per / 60);
  const s = Math.round(per % 60).toString().padStart(2, "0");
  return `${m}:${s}`;
}

export function finish(paceText, race) {
  const [m, s] = paceText.split(":").map(Number);
  const total = (m * 60 + s) * MILES[race];
  const h = Math.floor(total / 3600);
  const mm = Math.floor((total % 3600) / 60).toString().padStart(2, "0");
  return h ? `${h}:${mm}` : `${mm} min`;
}

console.log(pace(2 * 3600 + 4 * 60 + 37, MILES.half)); // 9:31
console.log(finish("9:15", "10K"));
'''

TRIP_YAML = """# The trip, for the packing script and the shared calendar.
trip: Japan
travelers: [Dana, Sam]
out: 2027-02-20
back: 2027-03-06
stays:
  - city: Tokyo
    nights: 4
    confirmation: TK-55190
  - city: Hakone
    nights: 1
    confirmation: HK-2207
  - city: Kyoto
    nights: 4
    confirmation: null   # still to book
  - city: Osaka
    nights: 2
    confirmation: null
budget:
  currency: USD
  total: 9500
"""

CABINET_CSV = """item,style,color,qty,unit_price,total
Base cabinet 36in,Shaker,Harbor Blue,4,612.00,2448.00
Base cabinet 24in,Shaker,Harbor Blue,3,488.00,1464.00
Drawer base 18in,Shaker,Harbor Blue,2,702.00,1404.00
Island base 48in,Shaker,Harbor Blue,2,844.00,1688.00
Upper 30in,Shaker,White,5,398.00,1990.00
Upper 36in,Shaker,White,2,452.00,904.00
Pantry tower,Shaker,White,1,1520.00,1520.00
Soft-close upgrade,,,1,450.00,450.00
Crown molding,,White,1,982.00,982.00
"""


def run_log_csv(longs) -> bytes:
    lines = ["date,type,miles,pace,minutes,note"]
    for day, mi, p in longs:
        m, s = p.split(":")
        lines.append(f"{day},long,{mi},{p},{int(mi * (int(m) + int(s) / 60))},{'skipped, knee' if day == '2026-09-06' else ''}")
    lines.append("2026-10-18,race,13.1,9:31,125,2:04:37 chip time")
    return ("\n".join(lines) + "\n").encode()


def insurance_xlsx() -> bytes:
    N, F = sf.N, sf.F
    rows = [["Insurer", "Annual premium", "Deductible", "Rebuild cover", "Water backup", "Score"],
            ["Granite Shield (renewal)", N(1580, "money"), N(1000, "money"), N(520000, "money"), "Yes", F("ROUND(D2/B2,0)", 329, "int")],
            ["Harborline Mutual", N(1445, "money"), N(1500, "money"), N(495000, "money"), "Add $60", F("ROUND(D3/B3,0)", 343, "int")],
            ["Cobalt Home", N(1512, "money"), N(1000, "money"), N(540000, "money"), "Yes", F("ROUND(D4/B4,0)", 357, "int")],
            ["Average", F("AVERAGE(B2:B4)", 1512.33, "money"), F("AVERAGE(C2:C4)", 1166.67, "money"), F("AVERAGE(D2:D4)", 518333.33, "money"), None, None]]
    coverage = [["Item", "Granite Shield", "Harborline", "Cobalt"],
                ["Dwelling", "Replacement", "Replacement", "Extended +25%"],
                ["Personal property", "50%", "50%", "70%"],
                ["Liability", "$300,000", "$300,000", "$500,000"],
                ["Kitchen rider needed", "No", "Yes", "No"]]
    history = [["Year", "Premium", "Change"], [2023, N(1180, "money"), None], [2024, N(1240, "money"), F("B3/B2-1", 0.0508, "percent")],
               [2025, N(1320, "money"), F("B4/B3-1", 0.0645, "percent")], [2026, N(1580, "money"), F("B5/B4-1", 0.197, "percent")]]
    return sf.xlsx("Home insurance quotes 2027", "Dana Okafor", [("Quotes", [26, 16, 14, 16, 14, 10], rows), ("Coverage", [22, 16, 16, 16], coverage), ("History", [8, 12, 10], history)])


def budget_xlsx() -> bytes:
    N, F = sf.N, sf.F
    cats = [("Mortgage", 2150), ("Groceries", 900), ("Utilities", 310), ("Insurance", 245), ("Car", 280), ("Savings", 1500), ("Fun and travel", 600), ("Everything else", 1915)]
    rows = [["Category", "Monthly", "Yearly", "Share"]]
    for i, (c, v) in enumerate(cats, 2):
        rows.append([c, N(v, "money"), F(f"B{i}*12", v * 12, "money"), F(f"B{i}/B$10", round(v / 7900, 4), "percent")])
    rows.append(["Total", F("SUM(B2:B9)", 7900, "money"), F("SUM(C2:C9)", 94800, "money"), F("SUM(D2:D9)", 1, "percent")])
    months = [["Month", "Planned", "Spent", "Left"]]
    spent = [7410, 7980, 7655, 8120, 7340, 9875, 7760, 7930, 8410, 7590, 7820, 8640]
    for i, (mo, s) in enumerate(zip(["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"], spent), 2):
        months.append([mo, N(7900, "money"), N(s, "money"), F(f"B{i}-C{i}", 7900 - s, "money")])
    months.append(["Year", F("SUM(B2:B13)", 94800, "money"), F("SUM(C2:C13)", sum(spent), "money"), F("SUM(D2:D13)", 94800 - sum(spent), "money")])
    goals = [["Goal", "Target", "Saved", "Done"], ["Emergency fund", N(24000, "money"), N(19500, "money"), F("C2/B2", 0.8125, "percent")],
             ["Japan", N(9500, "money"), N(9500, "money"), F("C3/B3", 1, "percent")], ["New car, 2029", N(12000, "money"), N(2400, "money"), F("C4/B4", 0.2, "percent")]]
    return sf.xlsx("Budget 2027", "Dana Okafor", [("Plan", [20, 12, 12, 10], rows), ("By month", [10, 12, 12, 12], months), ("Goals", [18, 12, 12, 10], goals)])


def neighbor_letter() -> bytes:
    return sf.docx("Letter to the neighbors", "Dana Okafor", [
        ("title", "A note about the noise"),
        ("p", "August 27, 2026"),
        ("p", "Dear neighbors,"),
        ("p", ["We're renovating our kitchen, and the noisy part starts ", ("Tuesday, September 1", "b"), ". Here is what to expect, so nothing comes as a surprise."]),
        ("h2", "When"),
        ("table", [["Dates", "What", "Noise"], ["Sept 1 to 9", "Demolition", "Loud"], ["Sept 10 to 28", "Plumbing and wiring", "Some"], ["Oct 13 to 23", "Cabinets", "Some"], ["Nov 9 to 10", "Counters", "Loud, briefly"]]),
        ("h2", "Our promises"),
        ("bullet", "No work before 8:00 or after 17:00, and none on Sundays."),
        ("bullet", "The dumpster stays on our driveway, not the street."),
        ("bullet", ["If anything bothers you, text us. We ", ("mean", "i"), " it."]),
        ("p", "Thank you for your patience. There will be a kitchen-warming party when it's done."),
        ("p", [("Dana and Sam", "b")]),
    ])


def contract_pdf(version: int) -> bytes:
    p = sf.Pdf(f"Renovation agreement, version {version}", f"Hollins & Vega Builders, agreement v{version}")
    p.banner("Renovation agreement", f"Hollins & Vega Builders and Dana Okafor. Version {version}{', signed' if version == 3 else ', draft'}")
    p.heading("1. Scope of work")
    p.para("The contractor will remove the wall between the kitchen and the dining room, rough in new plumbing and electrical work, "
           "install the owner's cabinets, template and install quartz counters through the owner's fabricator, tile the backsplash, "
           "and install lighting fixtures supplied by the owner.")
    p.bullets(["Demolition and haul-away of the existing cabinets and wall.", "Plumbing: move the sink supply 18 inches; new shutoffs.",
               "Electrical: two island outlets, an induction range circuit, six recessed lights, three pendant boxes.",
               "Drywall, patching and primer.", "Cabinet install including crown molding."])
    p.heading("2. Schedule")
    p.table([["Phase", "Start", "Finish"], ["Demolition", "Sept 1", "Sept 9"], ["Rough-in", "Sept 10", "Sept 28"], ["Drywall", "Sept 29", "Oct 9"],
             ["Cabinets", "Oct 13", "Oct 23"], ["Tile", "Nov 12", "Nov 20"], ["Lighting and final", "Nov 23", "Dec 9"]], [0.5, 0.25, 0.25])
    p.heading("3. Price and payments")
    price = {1: "$32,800", 2: "$31,400", 3: "$31,400"}[version]
    p.para(f"The contract price is {price}, payable as follows.")
    p.table([["Milestone", "Share", "Amount"], ["On signing", "25%", "$7,850"], ["Rough-in inspection passed", "25%", "$7,850"],
             ["Cabinets installed", "25%", "$7,850"], ["Final inspection passed", "25%", "$7,850"]], [0.5, 0.2, 0.3])
    if version >= 2:
        p.para("Changes from version 1: the beam allowance is removed (header found sufficient pending demolition), and the price is lowered accordingly.", font="F3")
    p.new_page()
    p.heading("4. Changes")
    p.para("Any change to the scope is agreed in writing before the work is done, with its price and its effect on the schedule. "
           "The contractor keeps a change log that the owner can see at any time.")
    p.heading("5. Permits and inspections")
    p.para("The contractor obtains the building and electrical permits and schedules every inspection. The owner gives access on inspection days.")
    p.heading("6. Warranty")
    p.para("Workmanship is warranted for two years from final inspection. Manufacturers' warranties pass to the owner.")
    p.heading("7. Signatures")
    if version == 3:
        p.para("Signed June 29, 2026: Rafael Vega, for Hollins & Vega Builders; Dana Okafor, owner.")
    else:
        p.para("Draft for review. Not signed.", font="F3")
    return p.write()


def permit_pdf() -> bytes:
    p = sf.Pdf("Building permit BP-26-11873", "City of Millbrook, Building Division")
    p.banner("Building permit BP-26-11873", "Issued August 19, 2026", (90, 60, 40))
    p.table([["Field", "Value"], ["Work", "Interior alteration: kitchen, remove non-bearing wall"], ["Valuation", "$31,400"],
             ["Contractor", "Hollins & Vega Builders"], ["Inspections", "Rough-in, final"], ["Expires", "August 19, 2027"]], [0.3, 0.7])
    p.para("Keep this permit posted where it can be seen from the street until the final inspection is passed.")
    return p.write()


def tax_pdf() -> bytes:
    p = sf.Pdf("2025 return summary", "Prepared for Dana Okafor and Sam Okafor")
    p.banner("2025 tax return summary", "Filed October 9, 2026 (extended)", (40, 90, 70))
    p.heading("Summary")
    p.table([["Line", "Amount"], ["Wages", "$148,200"], ["Interest and dividends", "$1,940"], ["Adjustments", "-$6,500"],
             ["Standard deduction", "-$29,200"], ["Taxable income", "$114,440"], ["Total tax", "$15,321"], ["Paid and withheld", "$15,733"], ["Refund", "$412"]], [0.6, 0.4])
    p.heading("Estimated payments for 2026")
    p.table([["Quarter", "Due", "Amount", "Paid"], ["Q1", "Apr 15", "$1,350", "Yes"], ["Q2", "Jun 15", "$1,350", "Yes"], ["Q3", "Sep 15", "$1,350", "Yes"], ["Q4", "Jan 15", "$1,350", "Not yet"]], [0.25, 0.25, 0.25, 0.25])
    p.chart([15321, 15733, 412], ["Tax", "Paid", "Refund"], (60, 130, 90), 120)
    p.new_page()
    p.heading("Notes for next year")
    p.bullets(["The kitchen is not deductible, but keep every receipt: it raises the house's basis.",
               "Start gathering documents in February.", "Ask about the energy credit for the induction range and the heat pump water heater."])
    return p.write()


def itinerary_pdf() -> bytes:
    p = sf.Pdf("Japan itinerary", "Dana and Sam, February 20 to March 6, 2027")
    p.banner("Japan, February 2027", "Two weeks: Tokyo, Hakone, Kyoto, Nara, Osaka", (170, 40, 40))
    stays = [("Tokyo", "Feb 21 to 25", "Hotel in Asakusa", "TK-55190"), ("Hakone", "Feb 25 to 26", "Ryokan with an onsen", "HK-2207"),
             ("Kyoto", "Feb 26 to Mar 2", "Guesthouse near Gion", "to book"), ("Osaka", "Mar 2 to 6", "Hotel by the river", "to book")]
    p.heading("Where we sleep")
    p.table([["City", "Dates", "Where", "Confirmation"]] + [list(s) for s in stays], [0.18, 0.24, 0.36, 0.22])
    for city, dates, _, _ in stays:
        p.heading(f"{city}, {dates}", 14)
        p.para({"Tokyo": "Land Sunday afternoon. Asakusa and the river walk, the museums in the park, a day of food markets.",
                "Hakone": "The loop by train, cable car and boat. One night at the ryokan, dinner and breakfast included.",
                "Kyoto": "Temples on the east side early, the bamboo grove, and a day trip to Nara for the deer park.",
                "Osaka": "Castle park, street food by the canal. Fly home Saturday at 17:30."}[city])
    p.new_page()
    p.heading("Money")
    p.chart([2340, 1500, 600, 2100, 1500], ["Flights", "Stays", "Trains", "Food", "Other"], (170, 40, 40), 140)
    p.para("Planned total for two: $9,500. Booked so far: $4,026.")
    return p.write()


def japan_deck() -> bytes:
    return sf.pptx("Japan plan for the family", "Dana Okafor", [
        ("Japan, February 2027", ["Dana and Sam", "February 20 to March 6"]),
        ("The route", ["Tokyo: 4 nights", "Hakone: 1 night in a ryokan", "Kyoto: 4 nights, with a day in Nara", "Osaka: 2 nights, fly home from there"]),
        ("While we're away", ["Priyanka feeds Miso twice a day", "Mail held at the post office", "Thermostat at 62", "Emergency contacts on the fridge"]),
        ("How to reach us", ["Phones work there: same numbers", "Hotel names and numbers on the printed itinerary", "Time difference: 14 hours ahead of home"]),
    ], accent="A8322D")


def kitchen_plan_svg() -> bytes:
    return sp.svg_floor_plan("Kitchen and dining, after the wall comes out", [
        ("Kitchen|13 ft x 11 ft 6 in", 40, 60, 300, 230, "#f4efe4"),
        ("Island|4 ft x 7 ft", 140, 150, 110, 60, "#d7e3ea"),
        ("Dining|12 ft x 11 ft 6 in", 340, 60, 260, 230, "#eef3ea"),
        ("Pantry", 40, 290, 90, 80, "#efe6d6"),
        ("Hall", 130, 290, 470, 80, "#f7f6f2")],
        notes=["Wall between kitchen and dining removed; existing header kept.", "Sink stays under the window; range moves to the island wall."])
