import SwiftUI

// s81 scaling knob: row count comes from the environment so one binary serves
// the 100 / 1k / 10k measurements.
@main
struct S81ControlApp: App {
    @State private var store = Store(
        rowCount: Int(ProcessInfo.processInfo.environment["S81_ROWS"] ?? "") ?? 100
    )

    var body: some Scene {
        WindowGroup {
            TaskListView(store: store)
        }
    }
}
