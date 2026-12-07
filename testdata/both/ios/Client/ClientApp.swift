import SwiftUI

@main
struct ClientApp: App {
    var body: some Scene {
        WindowGroup { ContentView() }
    }
}

struct ContentView: View {
    let count = 3
    var body: some View {
        VStack {
            Text("Client")
            Text("Save")
            Text("Hello, \("Ada")!")
            Text("\(count) notes")
            Text("Items: \(count)")
            Text("Welcome back")
        }
    }
}
