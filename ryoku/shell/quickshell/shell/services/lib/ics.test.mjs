import { createRequire } from "node:module";

process.env.TZ = "Europe/Madrid";
const require = createRequire(import.meta.url);
const { parse, normalizeUrl, hostName } = require("./ics.js");

let failed = 0;
function eq(actual, expected, message) {
    const a = JSON.stringify(actual);
    const e = JSON.stringify(expected);
    if (a === e) console.log("PASS " + message);
    else { failed++; console.log("FAIL " + message + "\n  expected " + e + "\n  got      " + a); }
}

const cal = (...lines) => ["BEGIN:VCALENDAR", "VERSION:2.0", ...lines, "END:VCALENDAR"].join("\r\n");
const ev = (...lines) => ["BEGIN:VEVENT", ...lines, "END:VEVENT"].join("\r\n");
const when = (e) => [e.date, e.time, e.endDate, e.endTime, e.text];
const run = (text, from = "2026-01-01", to = "2027-12-31") => parse(text, from, to).map(when);

// single events
eq(run(cal(ev("UID:a", "SUMMARY:Call", "DTSTART:20270105T090000Z", "DTEND:20270105T100000Z"))),
    [["2027-01-05", "10:00", "", "11:00", "Call"]], "UTC times show in local winter time");
eq(run(cal(ev("UID:a", "SUMMARY:Call", "DTSTART:20270705T090000", "DURATION:PT1H30M"))),
    [["2027-07-05", "09:00", "", "10:30", "Call"]], "floating time with a duration stays as written");
eq(run(cal(ev("UID:a", "SUMMARY:Trip", "DTSTART;VALUE=DATE:20270110", "DTEND;VALUE=DATE:20270113"))),
    [["2027-01-10", "", "2027-01-12", "", "Trip"]], "all-day end date is exclusive in ICS, inclusive here");
eq(run(cal(ev("UID:a", "SUMMARY:Day", "DTSTART;VALUE=DATE:20270110", "DTEND;VALUE=DATE:20270111"))),
    [["2027-01-10", "", "", "", "Day"]], "a one-day all-day event has no end date");
eq(run(cal(ev("UID:a", "SUMMARY:Review\\, budget\\; Q1 and a very lo", " ng title", "DTSTART:20270105T090000"))),
    [["2027-01-05", "09:00", "", "", "Review, budget; Q1 and a very long title"]], "folded and escaped text");
eq(run(cal(ev("UID:a", "SUMMARY:Gone", "STATUS:CANCELLED", "DTSTART:20270105T090000"))), [], "cancelled events are hidden");
eq(run(cal(ev("UID:a", "SUMMARY:Old", "DTSTART:20200105T090000"))), [], "events outside the window are dropped");
eq(run(cal(ev("UID:a", "SUMMARY:Call", "DTSTART:20270105T090000", "BEGIN:VALARM", "SUMMARY:Alarm", "DTSTART:19990101T000000", "END:VALARM"))),
    [["2027-01-05", "09:00", "", "", "Call"]], "alarm properties do not overwrite the event");
eq(run("<html>sign in</html>"), [], "a page that is not a calendar yields nothing");

// time zones, as Outlook writes them
const zone = (id, std, dst) => ["BEGIN:VTIMEZONE", "TZID:" + id,
    "BEGIN:STANDARD", "DTSTART:16010101T030000", "TZOFFSETFROM:" + dst, "TZOFFSETTO:" + std, "RRULE:FREQ=YEARLY;INTERVAL=1;BYDAY=-1SU;BYMONTH=10", "END:STANDARD",
    "BEGIN:DAYLIGHT", "DTSTART:16010101T020000", "TZOFFSETFROM:" + std, "TZOFFSETTO:" + dst, "RRULE:FREQ=YEARLY;INTERVAL=1;BYDAY=-1SU;BYMONTH=3", "END:DAYLIGHT",
    "END:VTIMEZONE"].join("\r\n");
const london = zone("GMT Standard Time", "+0000", "+0100");
const at = (stamp, tz = "GMT Standard Time") => cal(london, ev("UID:z", "SUMMARY:M", "DTSTART;TZID=" + tz + ":" + stamp));
eq(run(at("20270115T090000")), [["2027-01-15", "10:00", "", "", "M"]], "named zone in winter");
eq(run(at("20270715T090000")), [["2027-07-15", "10:00", "", "", "M"]], "named zone in summer");
eq(run(at("20270328T003000")), [["2027-03-28", "01:30", "", "", "M"]], "just before the spring change");
eq(run(at("20270328T033000")), [["2027-03-28", "04:30", "", "", "M"]], "just after the spring change");
eq(run(at("20270115T090000", "Nowhere/Unknown")), [["2027-01-15", "09:00", "", "", "M"]], "unknown zone falls back to local");

// recurrence
const rec = (rule, start = "20270104T090000", ...more) => cal(ev("UID:r", "SUMMARY:R", "DTSTART:" + start, "RRULE:" + rule, ...more));
const dates = (text, from, to) => parse(text, from || "2027-01-01", to || "2027-12-31").map((e) => e.date);
eq(dates(rec("FREQ=DAILY;COUNT=3")), ["2027-01-04", "2027-01-05", "2027-01-06"], "daily with count");
eq(dates(rec("FREQ=DAILY;INTERVAL=10;UNTIL=20270124T090000")), ["2027-01-04", "2027-01-14", "2027-01-24"], "until is inclusive");
eq(dates(rec("FREQ=WEEKLY;BYDAY=MO,WE;COUNT=4")), ["2027-01-04", "2027-01-06", "2027-01-11", "2027-01-13"], "weekly on two days");
eq(dates(rec("FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,SU;WKST=SU;COUNT=4", "20270104T090000")), ["2027-01-04", "2027-01-17", "2027-01-18", "2027-01-31"], "week start decides which Sunday belongs to the week");
eq(dates(rec("FREQ=MONTHLY;COUNT=3", "20270131T090000")), ["2027-01-31", "2027-03-31", "2027-05-31"], "months without the day are skipped");
eq(dates(rec("FREQ=MONTHLY;BYDAY=2TU;COUNT=3", "20270112T090000")), ["2027-01-12", "2027-02-09", "2027-03-09"], "second Tuesday");
eq(dates(rec("FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1;COUNT=3", "20270129T090000")), ["2027-01-29", "2027-02-26", "2027-03-31"], "last working day");
eq(dates(rec("FREQ=MONTHLY;BYMONTHDAY=-1;COUNT=3", "20270131T090000")), ["2027-01-31", "2027-02-28", "2027-03-31"], "last day of the month");
eq(dates(rec("FREQ=YEARLY", "20200229T090000"), "2020-01-01", "2028-12-31"), ["2020-02-29", "2024-02-29", "2028-02-29"], "leap day yearly");
eq(dates(rec("FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU;COUNT=2", "20270328T090000"), "2027-01-01", "2029-01-01"), ["2027-03-28", "2028-03-26"], "yearly by weekday");
eq(dates(rec("FREQ=DAILY", "20000101T090000"), "2027-01-01", "2027-01-03"), ["2027-01-01", "2027-01-02", "2027-01-03"], "an old endless series still reaches the window");
eq(dates(rec("FREQ=DAILY;COUNT=5", "20261230T090000"), "2027-01-01", "2027-12-31"), ["2027-01-01", "2027-01-02", "2027-01-03"], "count includes occurrences before the window");
eq(dates(rec("FREQ=DAILY;COUNT=3", "20270104T090000", "EXDATE:20270105T090000")), ["2027-01-04", "2027-01-06"], "excluded occurrence");
eq(dates(rec("FREQ=MONTHLY;BYMONTHDAY=15;COUNT=3", "20270106T090000")), ["2027-01-06", "2027-01-15", "2027-02-15"], "the start is an occurrence even off the pattern, and counts");

// moved and cancelled occurrences
const series = ev("UID:s", "SUMMARY:S", "DTSTART;TZID=GMT Standard Time:20270104T090000", "RRULE:FREQ=WEEKLY;COUNT=3");
const moved = ev("UID:s", "SUMMARY:Moved", "RECURRENCE-ID;TZID=GMT Standard Time:20270111T090000", "DTSTART;TZID=GMT Standard Time:20270112T150000");
const dropped = ev("UID:s", "SUMMARY:S", "STATUS:CANCELLED", "RECURRENCE-ID;TZID=GMT Standard Time:20270118T090000", "DTSTART;TZID=GMT Standard Time:20270118T090000");
eq(run(cal(london, moved, series, dropped)),
    [["2027-01-04", "10:00", "", "", "S"], ["2027-01-12", "16:00", "", "", "Moved"]], "overrides replace or remove one occurrence");

// weekly meeting keeps its wall clock across the change
eq(run(cal(london, ev("UID:w", "SUMMARY:W", "DTSTART;TZID=GMT Standard Time:20270322T090000", "RRULE:FREQ=WEEKLY;COUNT=2"))).map((e) => e[1]),
    ["10:00", "10:00"], "series keeps its hour through DST");

// ids
const ids = parse(cal(ev("UID:r", "SUMMARY:R", "DTSTART:20270104T090000", "RRULE:FREQ=DAILY;COUNT=3")), "2027-01-01", "2027-02-01").map((e) => e.id);
eq([new Set(ids).size, ids.every((i) => typeof i === "string" && i.startsWith("ics:"))], [3, true], "every occurrence has its own read-only id");
eq(parse(cal(ev("UID:a", "DTSTART:20270104T090000")), "2027-01-01", "2027-02-01")[0].readonly, true, "subscribed events are marked read-only");

// links
eq(normalizeUrl("  webcal://example.com/a.ics "), "https://example.com/a.ics", "webcal becomes https");
eq(normalizeUrl("https://outlook.live.com/owa/calendar/x/y/calendar.ics"), "https://outlook.live.com/owa/calendar/x/y/calendar.ics", "https is kept");
eq([normalizeUrl("file:///etc/passwd"), normalizeUrl("nonsense"), normalizeUrl("https://a b"), normalizeUrl('https://a/"\nx')], ["", "", "", ""], "anything else is refused");

eq([hostName("https://calendar.google.com/calendar/ical/x%40gmail.com/private-abc/basic.ics"), hostName("https://user:secret@example.com:8443?k=1")],
    ["calendar.google.com", "example.com:8443"], "only the host of a link is ever shown");

// rule corners
eq(dates(rec("FREQ=WEEKLY;BYDAY=MO;BYMONTH=2;COUNT=5", "20270201T090000"), "2027-01-01", "2028-12-31"),
    ["2027-02-01", "2027-02-08", "2027-02-15", "2027-02-22", "2028-02-07"], "weekly limited to a month");
eq(dates(rec("FREQ=YEARLY;BYDAY=MO;COUNT=5")), ["2027-01-04", "2027-01-11", "2027-01-18", "2027-01-25", "2027-02-01"], "yearly weekday without a month covers the year");
eq(dates(rec("FREQ=YEARLY;BYDAY=20MO;COUNT=2", "20270517T090000"), "2027-01-01", "2028-12-31"), ["2027-05-17", "2028-05-15"], "yearly ordinal counts from the start of the year");
eq(dates(rec("FREQ=YEARLY;BYMONTHDAY=15;COUNT=3", "20270115T090000")), ["2027-01-15", "2027-02-15", "2027-03-15"], "yearly month day without a month covers the year");
eq(dates(rec("FREQ=DAILY;BYMONTHDAY=-1;COUNT=3", "20270131T090000")), ["2027-01-31", "2027-02-28", "2027-03-31"], "daily limited to the last day of the month");
eq(dates(rec("FREQ=YEARLY;BYMONTH=3,1;BYMONTHDAY=1;BYSETPOS=1;COUNT=2", "20270101T090000"), "2027-01-01", "2028-12-31"), ["2027-01-01", "2028-01-01"], "month order in the rule does not matter");
eq(dates(rec("FREQ=YEARLY;BYWEEKNO=20;COUNT=3")), ["2027-01-04"], "a rule part that is not understood shows only the start");
const summer = cal(london, ev("UID:x", "SUMMARY:X", "DTSTART;TZID=GMT Standard Time:20270705T090000", "RDATE:20270712T080000Z"));
eq(run(summer).map((e) => e[0] + " " + e[1]), ["2027-07-05 10:00", "2027-07-12 10:00"], "an added date keeps its own time zone");
eq(dates(rec("FREQ=DAILY;COUNT=2", "20270104T090000", "RDATE:20270105T090000")), ["2027-01-04", "2027-01-05"], "an added date that repeats the rule shows once");

// a hostile or enormous feed must not stall the shell
function timed(text, limit, message) {
    const t0 = Date.now();
    const out = parse(text, "2026-01-01", "2029-12-31");
    const ms = Date.now() - t0;
    eq([ms < limit, out.length <= 20000], [true, true], message + " (" + ms + " ms, " + out.length + " events)");
    return out;
}
const many = (n, ...lines) => cal(...Array.from({ length: n }, (_, i) => ev("UID:h" + i, ...lines)));
timed(many(2000, "DTSTART:19700101T090000", "RRULE:FREQ=DAILY"), 1000, "thousands of old endless series");
timed(many(2000, "DTSTART:19700101T090000", "RRULE:FREQ=DAILY;COUNT=999999999"), 1000, "huge counts");
timed(many(2000, "DTSTART:19700101T090000", "RRULE:FREQ=DAILY;BYMONTH=2;BYMONTHDAY=30"), 3000, "rules that never match");
timed(many(200, "DTSTART:20270101T090000", "RRULE:FREQ=YEARLY;BYDAY=" + Array(3000).fill("MO").join(",")), 1000, "repeated rule values");
const bigZone = ["BEGIN:VTIMEZONE", "TZID:Z", ...Array(5000).fill("BEGIN:STANDARD\r\nDTSTART:19700101T000000\r\nTZOFFSETFROM:+0000\r\nTZOFFSETTO:+0000\r\nRRULE:FREQ=YEARLY;BYMONTH=1;BYDAY=1SU\r\nEND:STANDARD"), "END:VTIMEZONE"].join("\r\n");
timed(cal(bigZone, ...Array.from({ length: 3000 }, (_, i) => ev("UID:z" + i, "DTSTART;TZID=Z:20270101T090000"))), 1500, "an enormous time zone");
eq(timed(many(1, "DTSTART:19700101T090000", "RRULE:FREQ=DAILY"), 200, "one old daily series").length, 1461, "and it still fills the whole window");

// clock parts that only repeat the start time change nothing
eq(dates(rec("FREQ=DAILY;COUNT=3;BYHOUR=9;BYMINUTE=0;BYSECOND=0")), ["2027-01-04", "2027-01-05", "2027-01-06"], "BYHOUR matching the start");
eq(dates(rec("FREQ=DAILY;COUNT=3;BYHOUR=9,17")), ["2027-01-04"], "several hours a day are not supported");

// the limit is on time, so no rule shape gets round it
const nth = [];
for (let n = 6; n <= 53; n++) for (const d of ["MO", "TU", "WE", "TH", "FR", "SA", "SU"]) nth.push(n + d);
const every = Array.from({ length: 31 }, (_, i) => i + 1).join(",");
timed(many(300, "DTSTART:19000101T090000", "RRULE:FREQ=MONTHLY;COUNT=9999;BYMONTHDAY=" + every + ";BYDAY=" + nth.join(",")), 3000, "costly rules that match nothing");
const yearly = bigZone.replace(/BYDAY=1SU/g, "BYDAY=" + nth.join(","));
timed(cal(yearly, ev("UID:y", "DTSTART;TZID=Z:20270101T090000", "EXDATE;TZID=Z:" + Array.from({ length: 4000 }, (_, i) => (2030 + i) + "0101T090000").join(","))), 3000, "a costly zone over many years");
const long = timed(cal(ev("UID:" + "u".repeat(2000000), "SUMMARY:" + "s".repeat(100000), "DTSTART:19700101T090000", "RRULE:FREQ=DAILY")), 1000, "enormous names");
eq([long[0].id.length < 300, long[0].text.length], [true, 500], "names are cut short");

// limits must not change what is shown
const a = "u".repeat(300) + "a", b = "u".repeat(300) + "b";
eq(run(cal(ev("UID:" + a, "SUMMARY:A", "DTSTART:20270104T090000"), ev("UID:" + b, "SUMMARY:B", "DTSTART:20270104T090000"),
    ev("UID:" + a, "SUMMARY:A", "STATUS:CANCELLED", "RECURRENCE-ID:20270104T090000", "DTSTART:20270104T090000"))).map((e) => e[4]),
    ["B"], "long UIDs that differ late stay different events");
const twoDays = ["BEGIN:VTIMEZONE", "TZID:T",
    "BEGIN:STANDARD", "DTSTART:19701101T020000", "TZOFFSETFROM:+0100", "TZOFFSETTO:+0000", "RRULE:FREQ=YEARLY;BYMONTH=11;BYDAY=1SU", "END:STANDARD",
    "BEGIN:DAYLIGHT", "DTSTART:19700308T020000", "TZOFFSETFROM:+0000", "TZOFFSETTO:+0100", "RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=SU,MO;BYMONTHDAY=8,9,10,11,12,13,14", "END:DAYLIGHT",
    "END:VTIMEZONE"].join("\r\n");
eq(run(cal(twoDays, ev("UID:t", "SUMMARY:T", "DTSTART;TZID=T:20270310T090000")))[0][1], "09:00", "a zone rule naming two weekdays keeps its date");
// time runs out while the exclusions are being read
const realNow = Date.now;
let ticks = 0;
Date.now = () => (ticks++ < 40 ? 0 : 1e9);
const cut = parse(cal(ev("UID:c", "DTSTART:20270104T090000", "RRULE:FREQ=DAILY;COUNT=3",
    "EXDATE:" + Array(100).fill("20200101T090000").join(",") + ",20270105T090000")), "2027-01-01", "2027-12-31");
Date.now = realNow;
eq(cut, [], "an event whose exclusions were not all read is not shown");

process.exit(failed ? 1 : 0);
