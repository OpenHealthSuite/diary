package com.openhealthsuite.diary;

import org.junit.Test;

import java.util.Arrays;
import java.util.HashSet;
import java.util.Set;

import static org.junit.Assert.assertEquals;

public class ExportNamesTest {
    @Test
    public void sanitizeStripsSeparatorsAndControlCharacters() {
        assertEquals("reportfinalfile.csv", ExportNames.sanitizeDisplayName("re/port\\final:file\u0007.csv"));
    }

    @Test
    public void sanitizeTrimsWhitespace() {
        assertEquals("a.csv", ExportNames.sanitizeDisplayName("  a.csv  "));
    }

    @Test
    public void sanitizeFallsBackForUnusableInput() {
        assertEquals("export", ExportNames.sanitizeDisplayName(null));
        assertEquals("export", ExportNames.sanitizeDisplayName(""));
        assertEquals("export", ExportNames.sanitizeDisplayName("///"));
        assertEquals("export", ExportNames.sanitizeDisplayName(" \t\n "));
    }

    @Test
    public void uniqueKeepsAFreeName() {
        Set<String> taken = new HashSet<>(Arrays.asList("food_logs.csv"));
        assertEquals("diary.sqlite", ExportNames.uniqueDisplayName("diary.sqlite", taken));
    }

    @Test
    public void uniqueAppendsACounterBeforeTheExtension() {
        Set<String> taken = new HashSet<>(Arrays.asList("food_logs.csv", "food_logs (1).csv"));
        assertEquals("food_logs (2).csv", ExportNames.uniqueDisplayName("food_logs.csv", taken));
    }

    @Test
    public void uniqueHandlesNamesWithoutAnExtension() {
        Set<String> taken = new HashSet<>(Arrays.asList("export", "export (1)"));
        assertEquals("export (2)", ExportNames.uniqueDisplayName("export", taken));
    }
}