// read-only iCalendar (.ics) subscriptions, turned into the event shape of
// events.js. Shared by the Events singleton and the node tests.
// "wall" below is a clock reading packed with Date.UTC, before any time zone.

var DAY = 86400000;
// ceilings that keep a hostile or enormous feed from stalling the shell, which
// parses on its only thread. The one on time holds whatever the feed contains.
var TIME_LIMIT = 2000;
var MAX_EVENTS = 20000;
var MAX_OBSERVANCES = 500;
var MAX_UID = 255;
var MAX_TITLE = 500;
var WEEKDAYS = ["SU", "MO", "TU", "WE", "TH", "FR", "SA"];

function pad2(n) { return (n < 10 ? "0" : "") + n; }

function normalizeUrl(raw) {
    var url = (raw || "").trim().replace(/^webcals?:\/\//i, "https://");
    return /^https?:\/\/[^\s"'\\<>]+$/i.test(url) ? url : "";
}

// the path of a published calendar is its password, so only the host shows.
function hostName(url) {
    return url.replace(/^https?:\/\/(?:[^\/?#@]*@)?([^\/?#]+).*$/i, "$1");
}

function parseLine(line) {
    var quoted = false;
    for (var i = 0; i < line.length; i++) {
        var c = line[i];
        if (c === '"') quoted = !quoted;
        else if (c === ":" && !quoted) break;
    }
    var head = line.slice(0, i).split(";");
    var params = {};
    for (var j = 1; j < head.length; j++) {
        var eq = head[j].indexOf("=");
        params[head[j].slice(0, eq).toUpperCase()] = head[j].slice(eq + 1).replace(/^"|"$/g, "");
    }
    return { name: head[0].toUpperCase(), params: params, value: line.slice(i + 1) };
}

function parseTree(text) {
    var lines = (text || "").replace(/\r?\n[ \t]/g, "").split(/\r?\n/);
    var root = { type: "", props: [], children: [] };
    var stack = [root];
    for (var i = 0; i < lines.length; i++) {
        if (!lines[i]) continue;
        var p = parseLine(lines[i]);
        var top = stack[stack.length - 1];
        if (p.name === "BEGIN") {
            var child = { type: p.value.toUpperCase(), props: [], children: [] };
            top.children.push(child);
            stack.push(child);
        } else if (p.name === "END") {
            if (stack.length > 1) stack.pop();
        } else {
            top.props.push(p);
        }
    }
    return root;
}

function prop(comp, name) {
    for (var i = 0; i < comp.props.length; i++)
        if (comp.props[i].name === name) return comp.props[i];
    return null;
}

function value(comp, name) {
    var p = prop(comp, name);
    return p ? p.value : "";
}

function unescapeText(s) {
    return s.replace(/\\([\\;,nN])/g, function (m, c) { return c === "n" || c === "N" ? " " : c; });
}

function parseStamp(s) {
    var m = (s || "").trim().match(/^(\d{4})(\d{2})(\d{2})(?:T(\d{2})(\d{2})(\d{2})(Z?))?$/);
    if (!m) return null;
    return {
        wall: Date.UTC(+m[1], m[2] - 1, +m[3], +(m[4] || 0), +(m[5] || 0), +(m[6] || 0)),
        allDay: m[4] === undefined,
        utc: m[7] === "Z"
    };
}

function parseDuration(s) {
    var m = (s || "").match(/^([+-]?)P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$/);
    if (!m) return 0;
    var seconds = (+(m[2] || 0) * 7 + +(m[3] || 0)) * 86400 + +(m[4] || 0) * 3600 + +(m[5] || 0) * 60 + +(m[6] || 0);
    return (m[1] === "-" ? -1 : 1) * seconds * 1000;
}

function parseRule(s) {
    if (!s) return null;
    var raw = {};
    s.split(";").forEach(function (part) {
        var kv = part.split("=");
        raw[kv[0].toUpperCase()] = (kv[1] || "").toUpperCase();
    });
    // sorted and unique, so a long or shuffled list costs no more than a short one.
    function numbers(key, limit) {
        if (!raw[key]) return null;
        var seen = {};
        raw[key].split(",").forEach(function (s) {
            var n = parseInt(s, 10);
            if (n && Math.abs(n) <= limit) seen[n] = true;
        });
        return Object.keys(seen).map(Number).sort(function (a, b) { return a - b; });
    }
    var days = {};
    if (raw.BYDAY) {
        raw.BYDAY.split(",").forEach(function (d) {
            var day = WEEKDAYS.indexOf(d.slice(-2));
            var nth = parseInt(d.slice(0, -2), 10) || 0;
            if (day >= 0 && Math.abs(nth) <= 53) days[nth + ":" + day] = { nth: nth, day: day };
        });
    }
    return {
        freq: raw.FREQ,
        supported: ["DAILY", "WEEKLY", "MONTHLY", "YEARLY"].indexOf(raw.FREQ) >= 0
            && !raw.BYWEEKNO && !raw.BYYEARDAY,
        clock: [raw.BYHOUR, raw.BYMINUTE, raw.BYSECOND],
        interval: parseInt(raw.INTERVAL, 10) > 1 ? parseInt(raw.INTERVAL, 10) : 1,
        count: raw.COUNT ? +raw.COUNT : 0,
        until: raw.UNTIL ? parseStamp(raw.UNTIL) : null,
        wkst: Math.max(0, WEEKDAYS.indexOf(raw.WKST || "MO")),
        byMonth: numbers("BYMONTH", 12),
        byMonthDay: numbers("BYMONTHDAY", 31),
        bySetPos: numbers("BYSETPOS", 366),
        byDay: raw.BYDAY ? Object.keys(days).map(function (k) { return days[k]; }) : null
    };
}

function weekday(wall) { return new Date(wall).getUTCDay(); }

// day numbers of one month that a MONTHLY or YEARLY rule selects.
function monthDays(rule, year, month, startDay) {
    var length = new Date(Date.UTC(year, month + 1, 0)).getUTCDate();
    var first = weekday(Date.UTC(year, month, 1));
    var out = [];
    function onWeekday(d) {
        return !rule.byDay || rule.byDay.some(function (b) {
            if (b.day !== (first + d - 1) % 7) return false;
            if (b.nth > 0) return Math.ceil(d / 7) === b.nth;
            if (b.nth < 0) return -Math.ceil((length - d + 1) / 7) === b.nth;
            return true;
        });
    }
    if (rule.byMonthDay) {
        rule.byMonthDay.forEach(function (n) {
            var d = n > 0 ? n : length + n + 1;
            if (d >= 1 && d <= length && onWeekday(d)) out.push(d);
        });
    } else if (rule.byDay) {
        for (var d = 1; d <= length; d++)
            if (onWeekday(d)) out.push(d);
    } else if (startDay <= length) {
        out.push(startDay);
    }
    return out.sort(function (a, b) { return a - b; });
}

// day numbers, counted from January 1, for a yearly BYDAY with no month.
function yearDays(rule, year) {
    var first = weekday(Date.UTC(year, 0, 1));
    var length = (Date.UTC(year + 1, 0, 1) - Date.UTC(year, 0, 1)) / DAY;
    var out = [];
    function matches(b, d) {
        if (b.day !== (first + d - 1) % 7) return false;
        if (b.nth > 0) return Math.ceil(d / 7) === b.nth;
        if (b.nth < 0) return -Math.ceil((length - d + 1) / 7) === b.nth;
        return true;
    }
    for (var d = 1; d <= length; d++)
        if (rule.byDay.some(function (b) { return matches(b, d); })) out.push(d);
    return out;
}

// candidate wall times of the n-th period of a rule, in order.
function period(rule, start, n) {
    var s = new Date(start);
    var y = s.getUTCFullYear();
    var m = s.getUTCMonth();
    var midnight = Date.UTC(y, m, s.getUTCDate());
    var clock = start - midnight;
    var step = n * rule.interval;
    var out = [];
    var from;
    if (rule.freq === "DAILY") {
        from = midnight + step * DAY;
        var day = new Date(from);
        var length = new Date(Date.UTC(day.getUTCFullYear(), day.getUTCMonth() + 1, 0)).getUTCDate();
        var fits = (!rule.byMonth || rule.byMonth.indexOf(day.getUTCMonth() + 1) >= 0)
            && (!rule.byMonthDay || rule.byMonthDay.indexOf(day.getUTCDate()) >= 0
                || rule.byMonthDay.indexOf(day.getUTCDate() - length - 1) >= 0)
            && (!rule.byDay || rule.byDay.some(function (b) { return b.day === day.getUTCDay(); }));
        if (fits) out.push(from + clock);
    } else if (rule.freq === "WEEKLY") {
        from = midnight - ((s.getUTCDay() - rule.wkst + 7) % 7) * DAY + step * 7 * DAY;
        var wanted = rule.byDay ? rule.byDay.map(function (b) { return b.day; }) : [s.getUTCDay()];
        for (var i = 0; i < 7; i++) {
            if (wanted.indexOf((rule.wkst + i) % 7) < 0) continue;
            if (rule.byMonth && rule.byMonth.indexOf(new Date(from + i * DAY).getUTCMonth() + 1) < 0) continue;
            out.push(from + i * DAY + clock);
        }
    } else if (rule.freq === "YEARLY" && rule.byDay && !rule.byMonth && !rule.byMonthDay) {
        from = Date.UTC(y + step, 0, 1);
        out = yearDays(rule, y + step).map(function (d) { return from + (d - 1) * DAY + clock; });
    } else {
        var yearly = rule.freq === "YEARLY";
        from = yearly ? Date.UTC(y + step, 0, 1) : Date.UTC(y, m + step, 1);
        var base = new Date(from);
        var months = [base.getUTCMonth()];
        if (yearly) {
            var named = rule.byMonth || (rule.byMonthDay ? [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12] : [m + 1]);
            months = named.map(function (v) { return v - 1; });
        }
        months.forEach(function (month) {
            if (!yearly && rule.byMonth && rule.byMonth.indexOf(month + 1) < 0) return;
            monthDays(rule, base.getUTCFullYear(), month, s.getUTCDate()).forEach(function (d) {
                out.push(Date.UTC(base.getUTCFullYear(), month, d) + clock);
            });
        });
    }
    if (rule.bySetPos) {
        out = rule.bySetPos
            .map(function (p) { return out[p > 0 ? p - 1 : out.length + p]; })
            .filter(function (v) { return v !== undefined; })
            .sort(function (a, b) { return a - b; });
    }
    return { from: from, walls: out };
}

// whole periods between the start and a later time, less one for safety.
function periodsBefore(rule, start, wall) {
    var a = new Date(start);
    var b = new Date(wall);
    var units = (wall - start) / DAY;
    if (rule.freq === "WEEKLY") units /= 7;
    else if (rule.freq === "MONTHLY") units = (b.getUTCFullYear() - a.getUTCFullYear()) * 12 + b.getUTCMonth() - a.getUTCMonth();
    else if (rule.freq === "YEARLY") units = b.getUTCFullYear() - a.getUTCFullYear();
    return Math.max(0, Math.floor(units / rule.interval) - 1);
}

// several times a day is not supported; naming the start's own time changes nothing.
function repeatsClock(rule, start) {
    var d = new Date(start);
    var own = [d.getUTCHours(), d.getUTCMinutes(), d.getUTCSeconds()];
    return rule.clock.every(function (v, i) { return v === undefined || Number(v) === own[i]; });
}

// occurrences of a rule between firstWall and lastWall.
function expand(rule, start, firstWall, lastWall, untilPassed, deadline) {
    if (!rule.supported || !repeatsClock(rule, start)) return [start];
    var out = [];
    var count = 0;
    function take(wall) {
        count++;
        if (wall >= firstWall) out.push(wall);
    }
    // calendars show DTSTART even when it does not fit its own rule.
    if (period(rule, start, 0).walls.indexOf(start) < 0) take(start);
    if (rule.count && count >= rule.count) return out;
    // with a COUNT every earlier occurrence has to be counted.
    var n = rule.count || firstWall <= start ? 0 : periodsBefore(rule, start, firstWall);
    for (; Date.now() < deadline; n++) {
        var p = period(rule, start, n);
        if (!(p.from <= lastWall)) break;
        for (var i = 0; i < p.walls.length; i++) {
            var wall = p.walls[i];
            if (wall < start) continue;
            if (wall > lastWall || untilPassed(wall)) return out;
            take(wall);
            if (rule.count && count >= rule.count) return out;
        }
    }
    return out;
}

function offsetSeconds(s) {
    var m = (s || "").match(/^([+-])(\d{2})(\d{2})(\d{2})?$/);
    return m ? (m[1] === "-" ? -1 : 1) * (m[2] * 3600 + m[3] * 60 + +(m[4] || 0)) : 0;
}

function parseZones(calendar) {
    var zones = {};
    calendar.children.forEach(function (comp) {
        if (comp.type !== "VTIMEZONE") return;
        zones[value(comp, "TZID")] = { years: {}, observances: comp.children.slice(0, MAX_OBSERVANCES).map(function (obs) {
            var start = parseStamp(value(obs, "DTSTART"));
            var rule = parseRule(value(obs, "RRULE"));
            // more than a week of choices is no real clock change, only cost.
            if (rule && rule.byDay) rule.byDay = rule.byDay.slice(0, 7);
            if (rule && rule.byMonthDay) rule.byMonthDay = rule.byMonthDay.slice(0, 7);
            return {
                start: start ? start.wall : 0,
                from: offsetSeconds(value(obs, "TZOFFSETFROM")) * 1000,
                to: offsetSeconds(value(obs, "TZOFFSETTO")) * 1000,
                rule: rule
            };
        }) };
    });
    return zones;
}

// clock changes that can govern a time in the given year, oldest first.
function onsets(zone, year) {
    if (zone.years[year]) return zone.years[year];
    var out = [];
    zone.observances.forEach(function (o) {
        out.push({ onset: o.start, offset: o.to });
        if (!o.rule) return;
        var s = new Date(o.start);
        for (var y = year - 1; y <= year; y++) {
            if (y < s.getUTCFullYear()) continue;
            var month = o.rule.byMonth && o.rule.byMonth.length ? o.rule.byMonth[0] - 1 : s.getUTCMonth();
            var day = monthDays(o.rule, y, month, s.getUTCDate())[0];
            if (day === undefined) continue;
            var onset = Date.UTC(y, month, day, s.getUTCHours(), s.getUTCMinutes());
            if (!o.rule.until || onset <= o.rule.until.wall) out.push({ onset: onset, offset: o.to });
        }
    });
    out.sort(function (a, b) { return a.onset - b.onset; });
    zone.years[year] = out;
    return out;
}

function zoneOffset(zone, wall) {
    var list = onsets(zone, new Date(wall).getUTCFullYear());
    var low = 0;
    var high = list.length;
    while (low < high) {
        var mid = (low + high) >> 1;
        if (list[mid].onset <= wall) low = mid + 1;
        else high = mid;
    }
    if (low > 0) return list[low - 1].offset;
    var earliest = null;
    zone.observances.forEach(function (o) {
        if (!earliest || o.start < earliest.start) earliest = o;
    });
    return earliest ? earliest.from : 0;
}

// a property's time, with the zone it must be read in.
function readTime(p, zones) {
    var t = p ? parseStamp(p.value) : null;
    if (t) t.zone = !t.utc && !t.allDay && p.params.TZID ? zones[p.params.TZID] || null : null;
    return t;
}

// wall time in t's zone to a real instant; all-day and floating times stay put.
function instant(wall, t) {
    if (t.utc) return wall;
    if (t.zone) return wall - zoneOffset(t.zone, wall);
    if (t.allDay) return wall;
    var d = new Date(wall);
    return new Date(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate(), d.getUTCHours(), d.getUTCMinutes()).getTime();
}

function localStamp(ms, allDay) {
    var d = new Date(ms);
    if (allDay) return { date: d.toISOString().slice(0, 10), time: "" };
    return {
        date: d.getFullYear() + "-" + pad2(d.getMonth() + 1) + "-" + pad2(d.getDate()),
        time: pad2(d.getHours()) + ":" + pad2(d.getMinutes())
    };
}

function toEvent(uid, summary, startMs, duration, allDay) {
    var start = localStamp(startMs, allDay);
    var end = start;
    if (duration > 0) {
        end = localStamp(startMs + duration - (allDay ? DAY : 0), allDay);
        // ending at midnight does not occupy the next day.
        if (!allDay && end.time === "00:00" && end.date > start.date)
            end = { date: localStamp(startMs + duration - 1, false).date, time: "00:00" };
    }
    return {
        id: "ics:" + uid + ":" + startMs,
        date: start.date,
        endDate: end.date === start.date ? "" : end.date,
        time: start.time,
        endTime: duration > 0 ? end.time : "",
        text: summary,
        readonly: true
    };
}

// every occurrence that touches [fromDate, toDate], both "YYYY-MM-DD".
function parse(text, fromDate, toDate) {
    var deadline = Date.now() + TIME_LIMIT;
    var calendar = parseTree(text).children.filter(function (c) { return c.type === "VCALENDAR"; })[0];
    if (!calendar) return [];
    var zones = parseZones(calendar);
    var items = calendar.children.filter(function (c) { return c.type === "VEVENT"; });
    var overridden = {};
    items.forEach(function (item) {
        var id = readTime(prop(item, "RECURRENCE-ID"), zones);
        if (!id || Date.now() >= deadline) return;
        var key = "$" + value(item, "UID");
        (overridden[key] || (overridden[key] = {}))[instant(id.wall, id)] = true;
    });
    // two days of slack cover any zone offset.
    var firstWall = parseStamp(fromDate.replace(/-/g, "")).wall - 2 * DAY;
    var lastWall = parseStamp(toDate.replace(/-/g, "")).wall + 2 * DAY;
    var out = [];

    items.forEach(function (item) {
        if (out.length >= MAX_EVENTS || Date.now() >= deadline) return;
        var start = readTime(prop(item, "DTSTART"), zones);
        if (!start || value(item, "STATUS").toUpperCase() === "CANCELLED") return;
        var end = readTime(prop(item, "DTEND"), zones);
        var duration = end ? instant(end.wall, end) - instant(start.wall, start)
            : (prop(item, "DURATION") ? parseDuration(value(item, "DURATION")) : (start.allDay ? DAY : 0));
        var earliest = firstWall - Math.max(0, duration);
        var moved = overridden["$" + value(item, "UID")] || {};
        var uid = value(item, "UID").slice(0, MAX_UID);
        var summary = unescapeText(value(item, "SUMMARY")).trim().slice(0, MAX_TITLE);
        var single = !!prop(item, "RECURRENCE-ID");
        var rule = single ? null : parseRule(value(item, "RRULE"));
        var walls = [start.wall];
        if (rule) {
            walls = expand(rule, start.wall, earliest, lastWall, function (wall) {
                var u = rule.until;
                if (!u) return false;
                if (u.utc) return instant(wall, start) > u.wall;
                return wall > u.wall + (u.allDay ? DAY - 1 : 0);
            }, deadline);
        }
        var starts = walls.filter(function (wall) { return wall >= earliest && wall <= lastWall; })
            .map(function (wall) { return instant(wall, start); });
        var excluded = {};
        item.props.forEach(function (p) {
            if (p.name !== "EXDATE" && p.name !== "RDATE") return;
            p.value.split(",").forEach(function (v) {
                if (Date.now() >= deadline) return;
                var t = readTime({ value: v.split("/")[0], params: p.params }, zones);
                if (!t) return;
                // each added date is read in its own zone, not the series' one.
                if (p.name === "EXDATE") excluded[instant(t.wall, t)] = true;
                else if (t.wall >= earliest && t.wall <= lastWall) starts.push(instant(t.wall, t));
            });
        });
        // with exclusions left unread, a cancelled date could come back.
        if (Date.now() >= deadline) return;
        var seen = {};
        for (var i = 0; i < starts.length && out.length < MAX_EVENTS; i++) {
            var ms = starts[i];
            if (seen[ms] || excluded[ms] || (!single && moved[ms])) continue;
            seen[ms] = true;
            var e = toEvent(uid, summary, ms, duration, start.allDay);
            if (e.date <= toDate && (e.endDate || e.date) >= fromDate) out.push(e);
        }
    });
    out.sort(function (a, b) { return (a.date + a.time) < (b.date + b.time) ? -1 : 1; });
    return out;
}

if (typeof module !== "undefined" && module && module.exports) {
    module.exports = { parse, normalizeUrl, hostName };
}
