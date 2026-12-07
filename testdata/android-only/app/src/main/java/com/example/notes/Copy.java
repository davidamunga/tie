package com.example.notes;

import android.content.Context;

/** Uses the strings by their R names, so the build proves they still exist after tie strings import. */
public final class Copy {
    private Copy() {}

    public static String all(Context c, int notes) {
        return c.getString(R.string.app_name)
            + c.getString(R.string.save_note)
            + c.getString(R.string.greeting, "Ada")
            + c.getString(R.string.shared_by, "Ada", "Monday")
            + c.getString(R.string.sync_progress, 1, 2)
            + c.getString(R.string.apostrophe)
            + c.getResources().getQuantityString(R.plurals.notes_count, notes, notes)
            + c.getText(R.string.styled)
            + c.getString(R.string.api_host)
            + c.getResources().getStringArray(R.array.sort_orders)[0];
    }
}
