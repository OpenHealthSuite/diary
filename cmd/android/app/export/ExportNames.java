package com.openhealthsuite.diary;

import java.util.Set;

public final class ExportNames {
    public static final String RELATIVE_PATH = "Download/";

    private ExportNames() {
    }

    public static String sanitizeDisplayName(String name) {
        if (name == null) {
            return "export";
        }
        StringBuilder cleaned = new StringBuilder();
        for (int i = 0; i < name.length(); i++) {
            char c = name.charAt(i);
            if (c < 0x20 || c == 0x7f || c == '/' || c == '\\' || c == ':') {
                continue;
            }
            cleaned.append(c);
        }
        String trimmed = cleaned.toString().trim();
        if (trimmed.isEmpty()) {
            return "export";
        }
        return trimmed;
    }

    public static String uniqueDisplayName(String desired, Set<String> taken) {
        if (!taken.contains(desired)) {
            return desired;
        }
        int dot = desired.lastIndexOf('.');
        String base = dot > 0 ? desired.substring(0, dot) : desired;
        String extension = dot > 0 ? desired.substring(dot) : "";
        for (int attempt = 1; ; attempt++) {
            String candidate = base + " (" + attempt + ")" + extension;
            if (!taken.contains(candidate)) {
                return candidate;
            }
        }
    }
}