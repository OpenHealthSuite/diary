package com.openhealthsuite.diary;

import android.content.ContentValues;
import android.content.Context;
import android.database.Cursor;
import android.net.Uri;
import android.provider.MediaStore;

import java.io.FileInputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.util.HashSet;
import java.util.Set;

public final class ExportHelper {
    private ExportHelper() {
    }

    public static String saveToDownloads(Context ctx, String srcPath, String displayName, String mimeType) throws Exception {
        String name = ExportNames.uniqueDisplayName(
                ExportNames.sanitizeDisplayName(displayName),
                existingDisplayNames(ctx));

        ContentValues values = new ContentValues();
        values.put(MediaStore.Downloads.DISPLAY_NAME, name);
        values.put(MediaStore.Downloads.MIME_TYPE, mimeType);
        values.put(MediaStore.Downloads.RELATIVE_PATH, ExportNames.RELATIVE_PATH);
        values.put(MediaStore.Downloads.IS_PENDING, 1);

        Uri uri = ctx.getContentResolver().insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, values);
        if (uri == null) {
            throw new Exception("the media store refused the insert");
        }

        try (InputStream in = new FileInputStream(srcPath);
             OutputStream out = ctx.getContentResolver().openOutputStream(uri)) {
            byte[] buffer = new byte[65536];
            int read;
            while ((read = in.read(buffer)) > 0) {
                out.write(buffer, 0, read);
            }
        }

        values.clear();
        values.put(MediaStore.Downloads.IS_PENDING, 0);
        ctx.getContentResolver().update(uri, values, null, null);

        return name;
    }

    private static Set<String> existingDisplayNames(Context ctx) {
        Set<String> names = new HashSet<>();
        try (Cursor cursor = ctx.getContentResolver().query(
                MediaStore.Downloads.EXTERNAL_CONTENT_URI,
                new String[]{MediaStore.Downloads.DISPLAY_NAME},
                MediaStore.Downloads.RELATIVE_PATH + " = ?",
                new String[]{ExportNames.RELATIVE_PATH},
                null)) {
            while (cursor != null && cursor.moveToNext()) {
                names.add(cursor.getString(0));
            }
        } catch (Exception e) {
            return names;
        }
        return names;
    }
}