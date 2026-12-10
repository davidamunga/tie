import SwiftUI
import os

@main
struct NotesApp: App {
    // One line of the app's own at startup, so saw stream --app notes shows something.
    init() {
        Logger(subsystem: "com.example.notes", category: "app").notice("Notes started")
    }

    var body: some Scene {
        WindowGroup { ContentView() }
    }
}

/// Shows tie's strings, from its Tie table.
struct ContentView: View {
    let count = 3
    var body: some View {
        VStack {
            Text("app.title", tableName: "Tie")
            Text("app.save", tableName: "Tie")
            Text(String(format: NSLocalizedString("app.greeting", tableName: "Tie", comment: ""), "Ada"))
            Text(String.localizedStringWithFormat(NSLocalizedString("app.notes", tableName: "Tie", comment: ""), count))
        }
    }
}
