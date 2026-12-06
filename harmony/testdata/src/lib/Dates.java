// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Media Authors

package lib;

import java.text.DateFormat;
import java.text.ParseException;
import java.text.SimpleDateFormat;
import java.util.Calendar;
import java.util.Date;
import java.util.Locale;
import java.util.SimpleTimeZone;
import java.util.TimeZone;

// Formatting and parsing dates in time zones: java.text has the offsets
// java.util has.
public class Dates {
    public static void main(String[] args) throws ParseException {
        long[] times = { 1736899200000L, 1752537600000L, 1741503600000L, 1762063200000L,
                -2208988800000L, 1338508800000L };
        String[] ids = { "America/New_York", "Europe/London", "Europe/Moscow", "Australia/Sydney", "GMT+05:30" };
        SimpleDateFormat f = new SimpleDateFormat("yyyy-MM-dd HH:mm:ss Z", Locale.US);
        for (String id : ids) {
            f.setTimeZone(TimeZone.getTimeZone(id));
            StringBuilder b = new StringBuilder(id + ":");
            for (long t : times) {
                b.append(" [").append(f.format(new Date(t))).append(']');
            }
            System.out.println(b);
        }
        SimpleDateFormat z = new SimpleDateFormat("MMM d HH:mm zzz", Locale.US);
        z.setTimeZone(TimeZone.getTimeZone("America/New_York"));
        System.out.println(z.format(new Date(times[0])) + " | " + z.format(new Date(times[1])));

        SimpleTimeZone custom = new SimpleTimeZone(-8 * 3600000, "Custom", Calendar.MARCH, 2, Calendar.SUNDAY, 7200000,
                Calendar.NOVEMBER, 1, Calendar.SUNDAY, 7200000);
        f.setTimeZone(custom);
        System.out.println("custom: " + f.format(new Date(times[0])) + " | " + f.format(new Date(times[1])));
        custom.setRawOffset(-7 * 3600000);
        f.setTimeZone(custom);
        System.out.println("custom changed: " + f.format(new Date(times[1])));

        SimpleDateFormat p = new SimpleDateFormat("yyyy-MM-dd HH:mm", Locale.US);
        p.setTimeZone(TimeZone.getTimeZone("America/New_York"));
        String[] locals = { "2025-07-15 12:00", "2025-01-15 12:00", "2025-03-09 02:30", "1900-01-01 00:00" };
        for (String s : locals) {
            System.out.println("parse " + s + ": " + p.parse(s).getTime());
        }
        SimpleDateFormat q = new SimpleDateFormat("yyyy-MM-dd HH:mm Z", Locale.US);
        System.out.println("parse zone: " + q.parse("2025-07-15 12:00 -0400").getTime());

        DateFormat d = DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.MEDIUM, Locale.US);
        d.setTimeZone(TimeZone.getTimeZone("Asia/Kolkata"));
        System.out.println(d.format(new Date(times[1])));
        TimeZone.setDefault(TimeZone.getTimeZone("America/New_York"));
        System.out.println(DateFormat.getTimeInstance(DateFormat.SHORT, Locale.US).format(new Date(times[1])));
        System.out.println(new SimpleDateFormat("HH:mm Z", Locale.US).format(new Date(times[0])));
    }
}
