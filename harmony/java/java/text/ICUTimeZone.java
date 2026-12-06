// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package java.text;

import java.util.Date;
import java.util.TimeZone;

import org.apache.harmony.luni.internal.util.ZoneInfo;

/**
 * An ICU4J time zone with the offsets of a java.util.TimeZone, so that
 * the ICU4J formats behind java.text format and parse times as
 * java.util.Calendar has them, whatever zone data ICU4J has.
 */
final class ICUTimeZone extends com.ibm.icu.util.TimeZone {
    private static final long serialVersionUID = -4419617326314566744L;

    private TimeZone zone;

    private ICUTimeZone(TimeZone zone) {
        this.zone = zone;
        setID(zone.getID());
    }

    /**
     * Returns an ICU4J zone with the offsets of zone, as they change.
     */
    static ICUTimeZone of(TimeZone zone) {
        return new ICUTimeZone(zone);
    }

    @Override
    public int getOffset(int era, int year, int month, int day, int dayOfWeek,
            int milliseconds) {
        return zone.getOffset(era, year, month, day, dayOfWeek, milliseconds);
    }

    @Override
    public int getOffset(long date) {
        return zone.getOffset(date);
    }

    /**
     * Sets offsets to the raw and daylight offsets at a time. For a local
     * time, they are those that take it to the time java.util.Calendar
     * gives it, which in a gap the clocks skip are not those in effect.
     */
    @Override
    public void getOffset(long date, boolean local, int[] offsets) {
        long time = date;
        if (local) {
            if (zone instanceof ZoneInfo) {
                time = ((ZoneInfo) zone).timeOfLocal(date);
            } else {
                // As GregorianCalendar: the local time taken as standard
                // time, less daylight time if that is then in effect.
                time -= zone.getRawOffset();
                time -= zone.getOffset(time) - zone.getRawOffset();
            }
        }
        int total = local ? (int) (date - time) : zone.getOffset(time);
        offsets[0] = zone instanceof ZoneInfo ? ((ZoneInfo) zone).getRawOffset(time)
                : zone.getRawOffset();
        offsets[1] = total - offsets[0];
    }

    @Override
    public void setRawOffset(int offsetMillis) {
        zone.setRawOffset(offsetMillis);
    }

    @Override
    public int getRawOffset() {
        return zone.getRawOffset();
    }

    @Override
    public int getDSTSavings() {
        return zone.getDSTSavings();
    }

    @Override
    public boolean useDaylightTime() {
        return zone.useDaylightTime();
    }

    @Override
    public boolean inDaylightTime(Date date) {
        return zone.inDaylightTime(date);
    }

    @Override
    public boolean hasSameRules(com.ibm.icu.util.TimeZone other) {
        return other instanceof ICUTimeZone
                && zone.hasSameRules(((ICUTimeZone) other).zone);
    }

    @Override
    public Object clone() {
        ICUTimeZone z = (ICUTimeZone) super.clone();
        z.zone = (TimeZone) zone.clone();
        return z;
    }
}
