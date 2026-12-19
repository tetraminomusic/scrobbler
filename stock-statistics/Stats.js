function dateOnly(value) {
    var parts = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value);
    if (!parts) return NaN;
    var year = Number(parts[1]), month = Number(parts[2]), day = Number(parts[3]);
    if (year < 1970 || year > 2099) return NaN;
    var date = new Date(Date.UTC(year, month - 1, day));
    return date.getUTCMonth() === month - 1 && date.getUTCDate() === day ? date.getTime() / 1000 : NaN;
}

function dateParts(date) {
    return [date.getUTCFullYear(), date.getUTCMonth() + 1, date.getUTCDate()];
}

function daysInMonth(year, month) {
    return new Date(Date.UTC(year, month, 0)).getUTCDate();
}

function dateString(parts) {
    return parts[0] + "-" + pad(parts[1]) + "-" + pad(parts[2]);
}

function dateLabel(parts) {
    return pad(parts[2]) + "." + pad(parts[1]) + "." + parts[0];
}

function pad(value) {
    return value < 10 ? "0" + value : String(value);
}

function period(mode, year, now, first, last) {
    if (mode === "custom") {
        var lo = dateOnly(first), hi = dateOnly(last);
        return (isFinite(lo) && isFinite(hi) && lo <= hi) ? [lo, hi + 86400] : [0, 0];
    }
    var y = now.getUTCFullYear(), m = now.getUTCMonth(), d = now.getUTCDate();
    if (mode === "day") return [Date.UTC(y, m, d) / 1000, Date.UTC(y, m, d + 1) / 1000];
    if (mode === "week") {
        var offset = (now.getUTCDay() + 6) % 7;
        return [Date.UTC(y, m, d - offset) / 1000, Date.UTC(y, m, d - offset + 7) / 1000];
    }
    if (mode === "month") return [Date.UTC(y, m, 1) / 1000, Date.UTC(y, m + 1, 1) / 1000];
    if (mode === "year") return [Date.UTC(year, 0, 1) / 1000, Date.UTC(year + 1, 0, 1) / 1000];
    return [0, Infinity];
}

function durationLabel(seconds) {
    var m = Math.floor(seconds / 60), s = seconds % 60;
    if (m >= 60) return Math.floor(m / 60) + " ч " + (m % 60) + " мин";
    return m + " мин " + s + " с";
}
