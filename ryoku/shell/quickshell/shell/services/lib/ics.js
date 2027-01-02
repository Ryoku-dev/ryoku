// read-only iCalendar (.ics) subscriptions, turned into the event shape of
// events.js. Shared by the Events singleton and the node tests.
// "wall" below is a clock reading packed with Date.UTC, before any time zone.

var DAY = 86400000;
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
    function numbers(key) { return raw[key] ? raw[key].split(",").map(Number) : null; }
    return {
        freq: raw.FREQ,
        interval: Math.max(1, +(raw.INTERVAL || 1)),
        count: raw.COUNT ? +raw.COUNT : 0,
        until: raw.UNTIL ? parseStamp(raw.UNTIL) : null,
        wkst: Math.max(0, WEEKDAYS.indexOf(raw.WKST || "MO")),
        byMonth: numbers("BYMONTH"),
        byMonthDay: numbers("BYMONTHDAY"),
        bySetPos: numbers("BYSETPOS"),
        byDay: raw.BYDAY ? raw.BYDAY.split(",").map(function (d) {
            return { nth: parseInt(d.slice(0, -2), 10) || 0, day: WEEKDAYS.indexOf(d.slice(-2)) };
        }) : null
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
        var fits = (!rule.byMonth || rule.byMonth.indexOf(day.getUTCMonth() + 1) >= 0)
            && (!rule.byMonthDay || rule.byMonthDay.indexOf(day.getUTCDate()) >= 0)
            && (!rule.byDay || rule.byDay.some(function (b) { return b.day === day.getUTCDay(); }));
        if (fits) out.push(from + clock);
    } else if (rule.freq === "WEEKLY") {
        from = midnight - ((s.getUTCDay() - rule.wkst + 7) % 7) * DAY + step * 7 * DAY;
        var wanted = rule.byDay ? rule.byDay.map(function (b) { return b.day; }) : [s.getUTCDay()];
        for (var i = 0; i < 7; i++)
            if (wanted.indexOf((rule.wkst + i) % 7) >= 0) out.push(from + i * DAY + clock);
    } else {
        var yearly = rule.freq === "YEARLY";
        from = yearly ? Date.UTC(y + step, 0, 1) : Date.UTC(y, m + step, 1);
        var base = new Date(from);
        var months = yearly ? (rule.byMonth || [m + 1]).map(function (v) { return v - 1; }) : [base.getUTCMonth()];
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

function expand(rule, start, lastWall, untilPassed) {
    var out = [];
    if (["DAILY", "WEEKLY", "MONTHLY", "YEARLY"].indexOf(rule.freq) < 0) return [start];
    // calendars show DTSTART even when it does not fit its own rule.
    var first = period(rule, start, 0).walls.indexOf(start) >= 0;
    if (!first) out.push(start);
    if (rule.count === 1 && !first) return out;
    // the cap only stops a rule that can never match again.
    for (var n = 0; n < 40000; n++) {
        var p = period(rule, start, n);
        if (p.from > lastWall) break;
        for (var i = 0; i < p.walls.length; i++) {
            var wall = p.walls[i];
            if (wall < start) continue;
            if (wall > lastWall || untilPassed(wall)) return out;
            out.push(wall);
            if (rule.count && out.length >= rule.count) return out;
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
        zones[value(comp, "TZID")] = comp.children.map(function (obs) {
            var start = parseStamp(value(obs, "DTSTART"));
            return {
                start: start ? start.wall : 0,
                from: offsetSeconds(value(obs, "TZOFFSETFROM")) * 1000,
                to: offsetSeconds(value(obs, "TZOFFSETTO")) * 1000,
                rule: parseRule(value(obs, "RRULE"))
            };
        });
    });
    return zones;
}

function zoneOffset(observances, wall) {
    var year = new Date(wall).getUTCFullYear();
    var best = null;
    var earliest = null;
    observances.forEach(function (o) {
        var onsets = [o.start];
        if (o.rule) {
            for (var y = year - 1; y <= year; y++) {
                var s = new Date(o.start);
                if (y < s.getUTCFullYear()) continue;
                var month = o.rule.byMonth ? o.rule.byMonth[0] - 1 : s.getUTCMonth();
                var day = monthDays(o.rule, y, month, s.getUTCDate())[0];
                if (day === undefined) continue;
                var onset = Date.UTC(y, month, day, s.getUTCHours(), s.getUTCMinutes());
                if (!o.rule.until || onset <= o.rule.until.wall) onsets.push(onset);
            }
        }
        onsets.forEach(function (onset) {
            if (onset <= wall && (!best || onset > best.onset)) best = { onset: onset, offset: o.to };
        });
        if (!earliest || o.start < earliest.start) earliest = o;
    });
    return best ? best.offset : (earliest ? earliest.from : 0);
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
    var calendar = parseTree(text).children.filter(function (c) { return c.type === "VCALENDAR"; })[0];
    if (!calendar) return [];
    var zones = parseZones(calendar);
    var items = calendar.children.filter(function (c) { return c.type === "VEVENT"; });
    var overridden = {};
    items.forEach(function (item) {
        var id = readTime(prop(item, "RECURRENCE-ID"), zones);
        if (id) overridden[value(item, "UID") + ":" + instant(id.wall, id)] = true;
    });
    // two days of slack cover any zone offset.
    var lastWall = parseStamp(toDate.replace(/-/g, "")).wall + 2 * DAY;
    var out = [];

    items.forEach(function (item) {
        var start = readTime(prop(item, "DTSTART"), zones);
        if (!start || value(item, "STATUS").toUpperCase() === "CANCELLED") return;
        var end = readTime(prop(item, "DTEND"), zones);
        var duration = end ? instant(end.wall, end) - instant(start.wall, start)
            : (prop(item, "DURATION") ? parseDuration(value(item, "DURATION")) : (start.allDay ? DAY : 0));
        var uid = value(item, "UID");
        var summary = unescapeText(value(item, "SUMMARY")).trim();
        var single = !!prop(item, "RECURRENCE-ID");
        var rule = single ? null : parseRule(value(item, "RRULE"));
        var walls = [start.wall];
        if (rule) {
            walls = expand(rule, start.wall, lastWall, function (wall) {
                var u = rule.until;
                if (!u) return false;
                if (u.utc) return instant(wall, start) > u.wall;
                return wall > u.wall + (u.allDay ? DAY - 1 : 0);
            });
        }
        var excluded = {};
        item.props.forEach(function (p) {
            if (p.name !== "EXDATE" && p.name !== "RDATE") return;
            p.value.split(",").forEach(function (v) {
                var t = readTime({ value: v, params: p.params }, zones);
                if (!t) return;
                if (p.name === "RDATE") walls.push(t.wall);
                else excluded[instant(t.wall, t)] = true;
            });
        });
        walls.forEach(function (wall) {
            var ms = instant(wall, start);
            if (excluded[ms] || (!single && overridden[uid + ":" + ms])) return;
            var e = toEvent(uid, summary, ms, duration, start.allDay);
            if (e.date <= toDate && (e.endDate || e.date) >= fromDate) out.push(e);
        });
    });
    out.sort(function (a, b) { return (a.date + a.time) < (b.date + b.time) ? -1 : 1; });
    return out;
}

if (typeof module !== "undefined" && module && module.exports) {
    module.exports = { parse, normalizeUrl, hostName };
}
