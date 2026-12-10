package com.example.notes;

import android.app.Activity;
import android.os.Bundle;
import android.util.Log;
import android.widget.TextView;

/** Shows tie's strings, by the names tie gives them. */
public class MainActivity extends Activity {
    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        // One line of the app's own at startup, so saw stream --app notes shows something.
        Log.i("Notes", "Notes started");
        int count = 3;
        TextView text = new TextView(this);
        text.setText(getString(R.string.app_title) + "\n"
                + getString(R.string.app_save) + "\n"
                + getString(R.string.app_greeting, "Ada") + "\n"
                + getResources().getQuantityString(R.plurals.app_notes, count, count));
        setContentView(text);
    }
}
