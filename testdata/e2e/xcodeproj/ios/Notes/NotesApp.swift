import SwiftUI

@main
struct NotesApp: App {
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
