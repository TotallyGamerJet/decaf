// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: 2026 The Decaf Authors

package lib;

import java.util.*;

// Collect exercises java.util's collections.
public class Collect {
	enum Color { RED, GREEN, BLUE }

	public static void main(String[] args) {
		List<Integer> list = new ArrayList<Integer>();
		for (int i = 0; i < 20; i++) {
			list.add((i * 7919) % 23);
		}
		System.out.println(list);
		Collections.sort(list);
		System.out.println(list + " " + Collections.binarySearch(list, 14));
		Collections.reverse(list);
		System.out.println(list.subList(2, 6) + " max=" + Collections.max(list) + " min=" + Collections.min(list));
		Collections.shuffle(list, new Random(42));
		Collections.sort(list, Collections.reverseOrder());
		System.out.println(list);
		for (Iterator<Integer> it = list.iterator(); it.hasNext();) {
			if (it.next() % 2 == 0) {
				it.remove();
			}
		}
		System.out.println(list + " " + list.size() + " " + list.contains(7) + " " + list.indexOf(13));

		LinkedList<String> ll = new LinkedList<String>(Arrays.asList("b", "c"));
		ll.addFirst("a");
		ll.addLast("d");
		System.out.println(ll + " " + ll.removeFirst() + ll.removeLast() + " " + ll.peek());

		TreeMap<String, Integer> tm = new TreeMap<String, Integer>();
		String text = "the quick brown fox jumps over the lazy dog the end";
		for (String w : text.split(" ")) {
			Integer n = tm.get(w);
			tm.put(w, n == null ? 1 : n + 1);
		}
		System.out.println(tm);
		System.out.println(tm.headMap("fox") + " " + tm.tailMap("quick") + " " + tm.firstKey() + " " + tm.lastEntry());
		System.out.println(tm.descendingMap().keySet() + " " + tm.ceilingKey("p") + " " + tm.floorKey("p"));

		Map<String, Integer> hm = new HashMap<String, Integer>(tm);
		System.out.println(hm.size() + " " + hm.get("the") + " " + hm.containsKey("cat") + " " + hm.remove("dog") + " " + hm.size());
		System.out.println(new TreeMap<String, Integer>(hm).equals(tm) + " " + hm.keySet().containsAll(Arrays.asList("fox", "end")));

		LinkedHashMap<String, Integer> lru = new LinkedHashMap<String, Integer>(16, 0.75f, true) {
			protected boolean removeEldestEntry(Map.Entry<String, Integer> e) {
				return size() > 3;
			}
		};
		for (String s : "a b c a d e a f".split(" ")) {
			lru.put(s, s.charAt(0) - 'a');
		}
		System.out.println(lru);

		Set<String> ts = new TreeSet<String>(String.CASE_INSENSITIVE_ORDER);
		ts.addAll(Arrays.asList("Banana", "apple", "cherry", "APPLE", "date"));
		System.out.println(ts);
		Set<Integer> hs = new HashSet<Integer>();
		for (int i = 0; i < 100; i++) {
			hs.add(i % 17);
		}
		System.out.println(hs.size() + " " + new TreeSet<Integer>(hs));

		PriorityQueue<Integer> pq = new PriorityQueue<Integer>(Arrays.asList(5, 1, 9, 3, 7, 2));
		StringBuilder sb = new StringBuilder();
		while (!pq.isEmpty()) {
			sb.append(pq.poll()).append(' ');
		}
		System.out.println(sb.toString().trim());

		ArrayDeque<Integer> dq = new ArrayDeque<Integer>();
		for (int i = 0; i < 5; i++) {
			dq.push(i);
			dq.offerLast(-i);
		}
		System.out.println(dq + " " + dq.pop() + " " + dq.pollLast());

		EnumMap<Color, String> em = new EnumMap<Color, String>(Color.class);
		em.put(Color.BLUE, "sky");
		em.put(Color.RED, "rose");
		System.out.println(em + " " + EnumSet.complementOf(EnumSet.of(Color.GREEN)) + " " + EnumSet.allOf(Color.class)
				+ " " + Color.valueOf("GREEN").ordinal());

		int[] a = { 5, 3, 9, 1, 7 };
		Arrays.sort(a);
		System.out.println(Arrays.toString(a) + " " + Arrays.binarySearch(a, 7) + " " + Arrays.hashCode(a));
		String[][] deep = { { "x", "y" }, { "z" } };
		System.out.println(Arrays.deepToString(deep) + " " + Arrays.equals(new int[] { 1, 2 }, new int[] { 1, 2 }));
		Integer[] boxed = { 3, 1, 2 };
		Arrays.sort(boxed, Collections.reverseOrder());
		System.out.println(Arrays.asList(boxed) + " " + Arrays.asList(1, 2, 3).hashCode() + " " + list.equals(new ArrayList<Integer>(list)));
		long[] filled = new long[4];
		Arrays.fill(filled, 7L);
		System.out.println(Arrays.toString(Arrays.copyOfRange(filled, 1, 6)));

		List<String> fixed = Collections.unmodifiableList(Arrays.asList("x"));
		try {
			fixed.add("y");
		} catch (UnsupportedOperationException e) {
			System.out.println("unmodifiable");
		}
		try {
			new ArrayList<String>().iterator().next();
		} catch (NoSuchElementException e) {
			System.out.println("no such element");
		}
		List<Integer> cme = new ArrayList<Integer>(Arrays.asList(1, 2, 3));
		try {
			for (Integer i : cme) {
				cme.add(i);
			}
		} catch (ConcurrentModificationException e) {
			System.out.println("concurrent modification");
		}

		Vector<String> v = new Vector<String>(Arrays.asList("p", "q"));
		Hashtable<String, String> ht = new Hashtable<String, String>();
		ht.put("k", "v");
		Stack<Integer> st = new Stack<Integer>();
		st.push(1);
		st.push(2);
		System.out.println(v + " " + ht + " " + st.pop() + st.peek() + " " + Collections.nCopies(3, "ab") + " " + Collections.frequency(Arrays.asList(1, 2, 1), 1));
		BitSet bs = new BitSet();
		bs.set(1);
		bs.set(5, 9);
		bs.clear(6);
		System.out.println(bs + " " + bs.cardinality() + " " + bs.nextClearBit(5) + " " + bs.length());
		StringTokenizer tok = new StringTokenizer("a,b;;c", ",;");
		while (tok.hasMoreTokens()) {
			System.out.print(tok.nextToken() + "|");
		}
		System.out.println();
		Properties props = new Properties();
		props.setProperty("b", "2");
		props.setProperty("a", "1");
		System.out.println(new TreeMap<Object, Object>(props) + " " + props.getProperty("c", "none"));
		UUID u = new UUID(0x123456789abcdefL, 0xfedcba9876543210L);
		System.out.println(u + " " + UUID.nameUUIDFromBytes("media".getBytes()) + " " + UUID.fromString(u.toString()).equals(u));
	}
}
