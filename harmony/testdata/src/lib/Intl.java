// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package lib;

import java.util.Arrays;
import java.util.Calendar;
import java.util.Currency;
import java.util.Date;
import java.util.GregorianCalendar;
import java.util.Locale;
import java.util.MissingResourceException;
import java.util.SimpleTimeZone;
import java.util.TimeZone;

// Character properties, case mapping, locales, currencies, week data, time
// zones and calendars: the parts of java.lang and java.util whose data
// come from natives. It uses neither java.text nor Formatter, so it runs
// without ICU4J too.
public class Intl {
    public static void main(String[] args) {
        chars();
        cases();
        locales();
        currencies();
        weeks();
        zones();
        simpleZones();
        calendars();
    }

    static String hex(int v) {
        return Integer.toHexString(v);
    }

    static String hex(String s) {
        StringBuilder b = new StringBuilder();
        for (int i = 0; i < s.length(); i++) {
            if (i > 0) {
                b.append(' ');
            }
            b.append(hex(s.charAt(i)));
        }
        return b.toString();
    }

    static void chars() {
        int[] cps = { 'A', 'a', '5', '$', '_', ' ', '\t', '(', 0xa0, 0xbd, 0xe9,
                0xdf, 0x130, 0x131, 0x1c5, 0x300, 0x5d0, 0x627, 0x660, 0xf33,
                0x200b, 0x2028, 0x2163, 0xff21, 0xd800, 0xe000, 0x378, 0x10400,
                0x1d7ce, 0x1f601, -1, 0x110000 };
        for (int cp : cps) {
            StringBuilder b = new StringBuilder(hex(cp));
            b.append(" type=").append(Character.getType(cp));
            b.append(" dir=").append(Character.getDirectionality(cp));
            b.append(" num=").append(Character.getNumericValue(cp));
            b.append(" digit=").append(Character.digit(cp, 36)).append(',').append(Character.digit(cp, 10));
            b.append(" lower=").append(hex(Character.toLowerCase(cp)));
            b.append(" upper=").append(hex(Character.toUpperCase(cp)));
            b.append(" title=").append(hex(Character.toTitleCase(cp)));
            boolean[] is = { Character.isMirrored(cp), Character.isDefined(cp),
                    Character.isDigit(cp), Character.isLetter(cp),
                    Character.isLetterOrDigit(cp), Character.isLowerCase(cp),
                    Character.isUpperCase(cp), Character.isTitleCase(cp),
                    Character.isSpaceChar(cp), Character.isWhitespace(cp),
                    Character.isIdentifierIgnorable(cp),
                    Character.isJavaIdentifierStart(cp),
                    Character.isJavaIdentifierPart(cp),
                    Character.isUnicodeIdentifierStart(cp),
                    Character.isUnicodeIdentifierPart(cp) };
            b.append(' ');
            for (boolean v : is) {
                b.append(v ? '1' : '0');
            }
            if (cp >= 0 && cp <= 0xffff) {
                char c = (char) cp;
                boolean same = Character.getType(c) == Character.getType(cp)
                        && Character.getDirectionality(c) == Character.getDirectionality(cp)
                        && Character.toUpperCase(c) == Character.toUpperCase(cp)
                        && Character.isLetter(c) == Character.isLetter(cp)
                        && Character.isWhitespace(c) == Character.isWhitespace(cp)
                        && Character.isJavaIdentifierPart(c) == Character.isJavaIdentifierPart(cp)
                        && Character.digit(c, 16) == Character.digit(cp, 16);
                b.append(same ? " char=same" : " char=DIFFERS");
            }
            System.out.println(b);
        }
        System.out.println("digit radix 37: " + Character.digit('5', 37));
    }

    static void cases() {
        Locale tr = new Locale("tr"), lt = new Locale("lt");
        String[][] cases = {
            { "Straße", "U" }, { "ΟΔΟΣ", "L" }, { "ΟΔΟΣ ΟΔΟΣ.", "L" },
            { "Σ", "L" }, { "AΣ'Σ", "L" }, { "ﬀ ŉ ǰ", "U" },
            { "İ", "L" }, { "𐐀𐐨", "L" },
            { "𐐀𐐨", "U" }, { "MIXED case 123", "L" },
            { "MIXED case 123", "U" }, { "ǅ", "U" }, { "ǅ", "L" },
        };
        for (String[] c : cases) {
            String s = c[0];
            String r = c[1].equals("U") ? s.toUpperCase(Locale.US) : s.toLowerCase(Locale.US);
            System.out.println(c[1] + " " + hex(s) + " -> " + hex(r));
        }
        String[][] tcases = {
            { "TITLE", "L" }, { "title", "U" }, { "İ", "L" },
            { "Ì̇", "L" }, { "İ", "L" },
        };
        for (String[] c : tcases) {
            String s = c[0];
            String r = c[1].equals("U") ? s.toUpperCase(tr) : s.toLowerCase(tr);
            System.out.println("tr " + c[1] + " " + hex(s) + " -> " + hex(r));
        }
        String[][] lcases = {
            { "Ì", "L" }, { "J́x", "L" }, { "Ì", "L" }, { "I", "L" },
            { "i̇", "U" }, { "ị̇", "U" }, { "ȧ", "U" },
        };
        for (String[] c : lcases) {
            String s = c[0];
            String r = c[1].equals("U") ? s.toUpperCase(lt) : s.toLowerCase(lt);
            System.out.println("lt " + c[1] + " " + hex(s) + " -> " + hex(r));
        }
        String s = "already lower";
        System.out.println("same: " + (s == s.toLowerCase()) + " " + (s.toUpperCase() == s.toUpperCase()));
        System.out.println("equalsIgnoreCase: " + "STRASSE".equalsIgnoreCase("strasse") + " " + "Σ".equalsIgnoreCase("ς"));
    }

    static void locales() {
        Locale[] ls = { Locale.US, Locale.FRANCE, Locale.GERMAN, new Locale("EN", "gb"),
                new Locale("he", "IL"), new Locale("id"), new Locale("yi"),
                new Locale("xx", "YY", "ZZZ"), new Locale("", "CA"), new Locale("en", "", "V"),
                new Locale("en_us"), Locale.ROOT };
        for (Locale l : ls) {
            StringBuilder b = new StringBuilder("[" + l + "] ");
            b.append(l.getLanguage()).append('|').append(l.getCountry()).append('|').append(l.getVariant());
            b.append(" '").append(l.getDisplayName(Locale.US)).append("'");
            b.append(" '").append(l.getDisplayLanguage(Locale.US)).append("'");
            b.append(" '").append(l.getDisplayCountry(Locale.US)).append("'");
            b.append(" '").append(l.getDisplayVariant(Locale.US)).append("'");
            try {
                b.append(" iso3=").append(l.getISO3Language());
            } catch (MissingResourceException e) {
                b.append(" ").append(e.getMessage()).append(" (").append(e.getKey()).append(')');
            }
            try {
                b.append(" ").append(l.getISO3Country());
            } catch (MissingResourceException e) {
                b.append(" ").append(e.getMessage()).append(" (").append(e.getKey()).append(')');
            }
            System.out.println(b);
        }
        System.out.println("equal: " + new Locale("EN", "us").equals(Locale.US) + " " + new Locale("en", "US").hashCode());
        System.out.println("countries: " + Arrays.asList(Locale.getISOCountries()).containsAll(Arrays.asList("US", "DE", "JP", "BR")));
        System.out.println("languages: " + Arrays.asList(Locale.getISOLanguages()).containsAll(Arrays.asList("en", "de", "ja", "pt")));
        System.out.println("available: " + Arrays.asList(Locale.getAvailableLocales()).containsAll(Arrays.asList(Locale.US, Locale.FRANCE, Locale.JAPAN)));
        System.out.println("default: " + Locale.getDefault());
    }

    static void currencies() {
        Locale[] ls = { Locale.US, Locale.JAPAN, Locale.GERMANY, Locale.UK, new Locale("en", "AQ") };
        for (Locale l : ls) {
            Currency c = Currency.getInstance(l);
            if (c == null) {
                System.out.println(l + ": none");
                continue;
            }
            System.out.println(l + ": " + c + " " + c.getCurrencyCode() + " " + c.getDefaultFractionDigits()
                    + " " + hex(c.getSymbol(l)) + " " + c.getSymbol(Locale.ROOT) + " " + (c == Currency.getInstance(c.getCurrencyCode())));
        }
        try {
            Currency.getInstance("XYZ");
            System.out.println("XYZ accepted");
        } catch (IllegalArgumentException e) {
            System.out.println("XYZ: IllegalArgumentException");
        }
        try {
            Currency.getInstance(new Locale("en", "ZZ"));
            System.out.println("ZZ accepted");
        } catch (IllegalArgumentException e) {
            System.out.println("ZZ: IllegalArgumentException");
        }
        System.out.println("CHF " + Currency.getInstance("CHF").getDefaultFractionDigits() + " KWD "
                + Currency.getInstance("KWD").getDefaultFractionDigits());
    }

    static void weeks() {
        Locale[] ls = { Locale.US, Locale.GERMANY, Locale.FRANCE, Locale.UK, Locale.ENGLISH, Locale.FRENCH, new Locale("pt", "BR") };
        for (Locale l : ls) {
            Calendar c = Calendar.getInstance(TimeZone.getTimeZone("GMT"), l);
            System.out.println(l + ": " + c.getFirstDayOfWeek() + " " + c.getMinimalDaysInFirstWeek());
        }
    }

    // Instants: 2025-01-15, 2025-07-15, 1950-01-01, 1900-01-01 (midnight
    // UTC), and either side of the 2025 US transitions.
    static final long[] TIMES = { 1736899200000L, 1752537600000L, -631152000000L,
            -2208988800000L, 1741503599999L, 1741503600000L, 1762062299999L, 1762063200000L };

    static void zones() {
        String[] ids = { "America/New_York", "US/Eastern", "Europe/London", "Europe/Moscow",
                "Asia/Kolkata", "Australia/Sydney", "PST", "EST", "UTC", "GMT", "GMT+05:30", "GMT+5",
                "GMT-0330", "Foo/Bar", "Etc/GMT+5" };
        for (String id : ids) {
            TimeZone z = TimeZone.getTimeZone(id);
            StringBuilder b = new StringBuilder(id + ": " + z.getID() + " raw=" + z.getRawOffset()
                    + " dst=" + z.getDSTSavings() + " use=" + z.useDaylightTime());
            for (long t : TIMES) {
                b.append(' ').append(z.getOffset(t)).append(z.inDaylightTime(new Date(t)) ? "D" : "");
            }
            System.out.println(b);
        }
        TimeZone ny = TimeZone.getTimeZone("America/New_York");
        System.out.println(ny.getDisplayName(false, TimeZone.LONG, Locale.US) + "|"
                + ny.getDisplayName(true, TimeZone.LONG, Locale.US) + "|"
                + ny.getDisplayName(false, TimeZone.SHORT, Locale.US) + "|"
                + ny.getDisplayName(true, TimeZone.SHORT, Locale.US));
        System.out.println(TimeZone.getTimeZone("Asia/Kolkata").getDisplayName(false, TimeZone.LONG, Locale.US) + "|"
                + TimeZone.getTimeZone("GMT+05:30").getDisplayName(false, TimeZone.SHORT, Locale.US) + "|"
                + new SimpleTimeZone(3600000, "Custom").getDisplayName(Locale.US) + "|"
                + new SimpleTimeZone(-12600000, "Custom").getDisplayName(true, TimeZone.SHORT, Locale.US));
        try {
            ny.getDisplayName(false, 7, Locale.US);
        } catch (IllegalArgumentException e) {
            System.out.println("style: " + e.getMessage());
        }
        System.out.println("offset: " + ny.getOffset(GregorianCalendar.AD, 2025, Calendar.JULY, 15, Calendar.TUESDAY, 3600000)
                + " " + ny.getOffset(GregorianCalendar.AD, 2025, Calendar.JANUARY, 15, Calendar.WEDNESDAY, 3600000));
        System.out.println("same rules: " + ny.hasSameRules(TimeZone.getTimeZone("US/Eastern"))
                + " " + ny.hasSameRules(TimeZone.getTimeZone("America/Chicago"))
                + " " + ny.equals(TimeZone.getTimeZone("America/New_York"))
                + " " + ny.equals(TimeZone.getTimeZone("US/Eastern")));
        TimeZone shifted = TimeZone.getTimeZone("America/New_York");
        shifted.setRawOffset(-4 * 3600000);
        System.out.println("shifted: " + shifted.getRawOffset() + " " + shifted.getOffset(TIMES[0]) + " " + shifted.getOffset(TIMES[1]));
        System.out.println("ids: " + Arrays.asList(TimeZone.getAvailableIDs()).containsAll(Arrays.asList("America/New_York", "Europe/Paris", "PST", "UTC"))
                + " " + Arrays.asList(TimeZone.getAvailableIDs(-5 * 3600000)).containsAll(Arrays.asList("America/New_York", "EST"))
                + " " + Arrays.asList(TimeZone.getAvailableIDs(-5 * 3600000)).contains("Europe/Paris"));
        System.out.println("default: " + TimeZone.getDefault().getID());
        TimeZone.setDefault(ny);
        System.out.println("date: " + new Date(TIMES[0]) + " | " + new Date(TIMES[1]));
        TimeZone.setDefault(null);
        System.out.println("default again: " + TimeZone.getDefault().getID());
    }

    static void simpleZones() {
        SimpleTimeZone[] zs = {
            // US rules since 2007: second Sunday of March to first Sunday of November.
            new SimpleTimeZone(-8 * 3600000, "US", Calendar.MARCH, 2, Calendar.SUNDAY, 7200000,
                    Calendar.NOVEMBER, 1, Calendar.SUNDAY, 7200000),
            // EU rules: last Sunday of March to last Sunday of October, 01:00 UTC.
            new SimpleTimeZone(3600000, "EU", Calendar.MARCH, -1, Calendar.SUNDAY, 3600000, SimpleTimeZone.UTC_TIME,
                    Calendar.OCTOBER, -1, Calendar.SUNDAY, 3600000, SimpleTimeZone.UTC_TIME, 3600000),
            // Southern: first Sunday on or after October 1 to first Sunday on or after April 1, standard time.
            new SimpleTimeZone(10 * 3600000, "AU", Calendar.OCTOBER, 1, -Calendar.SUNDAY, 7200000, SimpleTimeZone.STANDARD_TIME,
                    Calendar.APRIL, 1, -Calendar.SUNDAY, 7200000, SimpleTimeZone.STANDARD_TIME, 3600000),
            // Day-of-month rules, half an hour of daylight time.
            new SimpleTimeZone(0, "DOM", Calendar.MAY, 10, 0, 0, Calendar.AUGUST, 20, 0, 0, 1800000),
            // The Sunday on or before the 20th.
            new SimpleTimeZone(0, "LE", Calendar.JUNE, -20, -Calendar.SUNDAY, 0, Calendar.SEPTEMBER, -20, -Calendar.SUNDAY, 0),
            new SimpleTimeZone(-5 * 3600000, "Fixed"),
        };
        long[] times = { 1736899200000L, 1752537600000L, 1741503599999L, 1741503600000L,
                1762063199999L, 1762063200000L, 1743296399999L, 1743296400000L, 1761440399999L,
                1761440400000L, 1746835200000L, 1755648000000L, 1750550400000L, -2208988800000L };
        for (SimpleTimeZone z : zs) {
            StringBuilder b = new StringBuilder(z.getID() + ": use=" + z.useDaylightTime() + " dst=" + z.getDSTSavings());
            for (long t : times) {
                b.append(' ').append(z.getOffset(t) / 60000).append(z.inDaylightTime(new Date(t)) ? "D" : "");
            }
            System.out.println(b);
        }
        SimpleTimeZone us = zs[0];
        System.out.println("fields: " + us.getOffset(GregorianCalendar.AD, 2025, Calendar.MARCH, 9, Calendar.SUNDAY, 7199999)
                + " " + us.getOffset(GregorianCalendar.AD, 2025, Calendar.MARCH, 9, Calendar.SUNDAY, 7200000)
                + " " + us.getOffset(GregorianCalendar.BC, 100, Calendar.JULY, 1, Calendar.SUNDAY, 0));
        SimpleTimeZone late = (SimpleTimeZone) us.clone();
        late.setStartYear(2030);
        System.out.println("start year: " + late.getOffset(1752537600000L) + " " + late.useDaylightTime()
                + " " + late.equals(us) + " " + us.equals(us.clone()) + " " + us.hasSameRules(zs[1]));
        try {
            new SimpleTimeZone(0, "Bad", 13, 1, 1, 0, 1, 1, 1, 0);
        } catch (IllegalArgumentException e) {
            System.out.println("bad month: IllegalArgumentException");
        }
        try {
            new SimpleTimeZone(0, "Bad", 1, 1, 1, 0, 2, 1, 1, 0, 3, 1, 0);
        } catch (IllegalArgumentException e) {
            System.out.println("bad mode: IllegalArgumentException");
        }
    }

    static String fields(Calendar c) {
        return c.get(Calendar.ERA) + " " + c.get(Calendar.YEAR) + "-" + (c.get(Calendar.MONTH) + 1) + "-" + c.get(Calendar.DATE)
                + " " + c.get(Calendar.HOUR_OF_DAY) + ":" + c.get(Calendar.MINUTE) + ":" + c.get(Calendar.SECOND)
                + " dow=" + c.get(Calendar.DAY_OF_WEEK) + " doy=" + c.get(Calendar.DAY_OF_YEAR)
                + " zone=" + c.get(Calendar.ZONE_OFFSET) + " dst=" + c.get(Calendar.DST_OFFSET);
    }

    static void calendars() {
        String[] ids = { "America/New_York", "Australia/Sydney", "Europe/Moscow", "Asia/Kolkata" };
        long[] times = { 1736899200000L, 1752537600000L, 1338508800000L, -2208988800000L, -631152000000L };
        for (String id : ids) {
            GregorianCalendar c = new GregorianCalendar(TimeZone.getTimeZone(id), Locale.US);
            for (long t : times) {
                c.setTimeInMillis(t);
                System.out.println(id + " " + t + ": " + fields(c));
            }
        }
        GregorianCalendar c = new GregorianCalendar(TimeZone.getTimeZone("America/New_York"), Locale.US);
        int[][] locals = {
            { 2025, Calendar.JULY, 15, 12, 0 }, { 2025, Calendar.MARCH, 9, 2, 30 },
            { 2025, Calendar.MARCH, 9, 3, 30 }, { 2025, Calendar.NOVEMBER, 2, 0, 30 },
            { 2025, Calendar.NOVEMBER, 2, 2, 30 }, { 1900, Calendar.JANUARY, 1, 0, 0 },
        };
        for (int[] l : locals) {
            c.clear();
            c.set(l[0], l[1], l[2], l[3], l[4]);
            long t = c.getTimeInMillis();
            System.out.println("local " + l[0] + "-" + (l[1] + 1) + "-" + l[2] + " " + l[3] + ":" + l[4] + " -> " + t + " " + fields(c));
        }
        c.setTimeInMillis(1741496400000L); // 2025-03-09 00:00 EST
        c.add(Calendar.DATE, 1);
        System.out.println("add day: " + c.getTimeInMillis() + " " + fields(c));
        c.add(Calendar.HOUR, 24);
        System.out.println("add hours: " + c.getTimeInMillis() + " " + fields(c));
        c.setTimeInMillis(1762056000000L); // 2025-11-02 00:00 EDT
        c.add(Calendar.DATE, 1);
        System.out.println("add day: " + c.getTimeInMillis() + " " + fields(c));
        GregorianCalendar s = new GregorianCalendar(new SimpleTimeZone(-8 * 3600000, "US", Calendar.MARCH, 2, Calendar.SUNDAY, 7200000,
                Calendar.NOVEMBER, 1, Calendar.SUNDAY, 7200000), Locale.US);
        s.setTimeInMillis(1752537600000L);
        System.out.println("simple: " + fields(s));
        s.clear();
        s.set(2025, Calendar.MARCH, 9, 2, 30);
        System.out.println("simple gap: " + s.getTimeInMillis());
    }
}
