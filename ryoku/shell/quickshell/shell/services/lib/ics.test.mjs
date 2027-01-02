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

process.exit(failed ? 1 : 0);
