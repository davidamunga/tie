package com.example.client;

import android.content.Context;

public final class Copy {
    private Copy() {}

    public static String all(Context c, int n) {
        return c.getString(R.string.save) + c.getString(R.string.greeting, "Ada")
            + c.getResources().getQuantityString(R.plurals.notes_count, n, n)
            + c.getString(R.string.channel_name);
    }
}
