// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package org.apache.harmony.luni.internal.util;

import java.util.Date;
import java.util.GregorianCalendar;
import java.util.TimeZone;

/**
 * The time zone of an ID in the tz database, with the offsets the zone has
 * had over time, from the natives of the class library (Go's time
 * package). TimeZone.getTimeZone returns these for zone IDs.
 */
public final class ZoneInfo extends TimeZone {
    private static final long serialVersionUID = 2653134537216586139L;

    // The zone's ID in the database; getID can be changed.
    private final String zone;

    // The standard offset when this was made, which getRawOffset reports.
    private final int raw;

    // The offset setRawOffset added.
    private int rawOffsetDiff;

    private ZoneInfo(String id) {
        setID(id);
        zone = id;
        raw = rawOffset(id, System.currentTimeMillis());
    }

    /**
     * Returns the zone with an ID, or null if there is none.
     */
    public static ZoneInfo get(String id) {
        if (id == null) {
            throw new NullPointerException();
        }
        return known(id) ? new ZoneInfo(id) : null;
    }

    /**
     * Returns the IDs of the zones.
     */
    public static String[] getAvailableIDs() {
        return ids();
    }

    /**
     * Returns the English name of the zone with an ID in standard or
     * daylight time, in the short or long style, or null if it has none.
     */
    public static String displayName(String id, boolean daylight, boolean longStyle) {
        String[] names = names(id);
        if (names == null) {
            return null;
        }
        return names[(daylight ? 2 : 0) + (longStyle ? 1 : 0)];
    }

    /**
     * Returns the "GMT+hh:mm" ID of a fixed offset, in milliseconds.
     */
    public static String customID(int offset) {
        int minutes = offset / 60000;
        char sign = '+';
        if (minutes < 0) {
            sign = '-';
            minutes = -minutes;
        }
        int hh = minutes / 60, mm = minutes % 60;
        return "GMT" + sign + (char) ('0' + hh / 10) + (char) ('0' + hh % 10) //$NON-NLS-1$
                + ':' + (char) ('0' + mm / 10) + (char) ('0' + mm % 10);
    }

    @Override
    public int getOffset(long time) {
        return offset(zone, time) + rawOffsetDiff;
    }

    /**
     * Returns the offset of standard time from UTC at a time.
     */
    public int getRawOffset(long time) {
        return rawOffset(zone, time) + rawOffsetDiff;
    }

    @Override
    public int getOffset(int era, int year, int month, int day, int dayOfWeek,
            int millis) {
        if (era != GregorianCalendar.BC && era != GregorianCalendar.AD) {
            throw new IllegalArgumentException("Illegal era " + era); //$NON-NLS-1$
        }
        if (month < 0 || month > 11) {
            throw new IllegalArgumentException("Illegal month " + month); //$NON-NLS-1$
        }
        if (day < 1 || day > 31) {
            throw new IllegalArgumentException("Illegal day " + day); //$NON-NLS-1$
        }
        if (dayOfWeek < 1 || dayOfWeek > 7) {
            throw new IllegalArgumentException("Illegal day of week " + dayOfWeek); //$NON-NLS-1$
        }
        if (millis < 0 || millis >= 86400000) {
            throw new IllegalArgumentException("Illegal millis " + millis); //$NON-NLS-1$
        }
        // The fields are local standard time.
        if (era == GregorianCalendar.BC) {
            year = 1 - year;
        }
        long local = Days.of(year, month, day) * 86400000L + millis;
        return getOffset(local - getRawOffset());
    }

    /**
     * Returns the time at which the clocks of this zone show a local time,
     * both in milliseconds. A local time that clocks show twice is the
     * later of the two times (that of standard time, at the end of
     * daylight time); one they skip is taken with the offset before.
     */
    public long timeOfLocal(long local) {
        int before = getOffset(local - 86400000L);
        int after = getOffset(local + 86400000L);
        if (getOffset(local - after) == after) {
            return local - after;
        }
        return local - before;
    }

    @Override
    public int getRawOffset() {
        return raw + rawOffsetDiff;
    }

    @Override
    public void setRawOffset(int offset) {
        rawOffsetDiff = offset - raw;
    }

    @Override
    public boolean useDaylightTime() {
        return getDSTSavings() != 0;
    }

    @Override
    public int getDSTSavings() {
        return savings(zone, System.currentTimeMillis());
    }

    @Override
    public boolean inDaylightTime(Date time) {
        return daylight(zone, time.getTime());
    }

    @Override
    public boolean hasSameRules(TimeZone other) {
        if (other instanceof ZoneInfo) {
            ZoneInfo z = (ZoneInfo) other;
            return rawOffsetDiff == z.rawOffsetDiff
                    && (zone.equals(z.zone) || sameRules(zone, z.zone));
        }
        return other != null && getRawOffset() == other.getRawOffset()
                && !useDaylightTime() && !other.useDaylightTime();
    }

    @Override
    public boolean equals(Object o) {
        return o instanceof ZoneInfo && getID().equals(((ZoneInfo) o).getID())
                && hasSameRules((ZoneInfo) o);
    }

    @Override
    public int hashCode() {
        return zone.hashCode() ^ rawOffsetDiff;
    }

    @Override
    public String toString() {
        return getClass().getName() + "[id=\"" + getID() + "\",offset=" //$NON-NLS-1$ //$NON-NLS-2$
                + getRawOffset() + ",dstSavings=" + getDSTSavings() //$NON-NLS-1$
                + ",useDaylight=" + useDaylightTime() + "]"; //$NON-NLS-1$ //$NON-NLS-2$
    }

    // The natives. Each takes a zone ID; times are milliseconds since the
    // epoch, offsets milliseconds.

    private static native String[] ids();

    private static native boolean known(String id);

    // The offset from UTC at a time.
    private static native int offset(String id, long time);

    // The offset of standard time from UTC at a time.
    private static native int rawOffset(String id, long time);

    private static native boolean daylight(String id, long time);

    // What daylight time adds in the next period of it within two years
    // after a time, or 0 if there is none.
    private static native int savings(String id, long time);

    // Whether two zones have had the same offsets.
    private static native boolean sameRules(String id1, String id2);

    // The short and long names of standard time, then of daylight time,
    // null for those it has none of; null if none.
    private static native String[] names(String id);

    /**
     * Day numbers, days since 1970-01-01, in GregorianCalendar's default
     * calendar: Julian before 1582-10-15, Gregorian after.
     */
    public static final class Days {
        private Days() {
        }

        // The day number of 1582-10-15, the first Gregorian date.
        private static final long CUTOVER = -141427;

        /**
         * Returns the day number of a date; month is 0-based.
         */
        public static long of(long year, int month, int day) {
            long g = gregorian(year, month + 1, day);
            return g >= CUTOVER ? g : julian(year, month + 1, day);
        }

        /**
         * Returns the year a day number falls in.
         */
        public static long yearOf(long days) {
            if (days >= CUTOVER) {
                // Howard Hinnant's civil_from_days.
                long z = days + 719468;
                long era = floorDiv(z, 146097);
                long doe = z - era * 146097;
                long yoe = (doe - doe / 1460 + doe / 36524 - doe / 146096) / 365;
                long doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
                long mp = (5 * doy + 2) / 153;
                long m = mp < 10 ? mp + 3 : mp - 9;
                return yoe + era * 400 + (m <= 2 ? 1 : 0);
            }
            // From the Julian day number.
            long c = days + 2440588 + 32082;
            long d = floorDiv(4 * c + 3, 1461);
            long e = c - floorDiv(1461 * d, 4);
            long m = floorDiv(5 * e + 2, 153);
            return d - 4800 + m / 10;
        }

        /**
         * Returns the day of the week of a day number, 0 for Sunday.
         */
        public static int weekday(long days) {
            return (int) floorMod(days + 4, 7);
        }

        // Howard Hinnant's days_from_civil; month is 1-based.
        private static long gregorian(long y, int m, int d) {
            y -= m <= 2 ? 1 : 0;
            long era = floorDiv(y, 400);
            long yoe = y - era * 400;
            long doy = (153 * (m + (m > 2 ? -3 : 9)) + 2) / 5 + d - 1;
            long doe = yoe * 365 + yoe / 4 - yoe / 100 + doy;
            return era * 146097 + doe - 719468;
        }

        // From the Julian day number; month is 1-based.
        private static long julian(long y, int m, int d) {
            long a = (14 - m) / 12;
            long y2 = y + 4800 - a;
            long m2 = m + 12 * a - 3;
            return d + (153 * m2 + 2) / 5 + 365 * y2 + floorDiv(y2, 4) - 32083 - 2440588;
        }

        static long floorDiv(long a, long b) {
            long q = a / b;
            return (a % b != 0 && (a < 0) != (b < 0)) ? q - 1 : q;
        }

        static long floorMod(long a, long b) {
            return a - floorDiv(a, b) * b;
        }
    }
}
