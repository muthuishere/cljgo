import Foundation
import Observation

// The seam. In the control this is plain Swift; in the real system the same
// surface is backed by the C++ core through a flat `extern "C"` ABI, so the
// views below do not change when the core lands.

struct Task: Identifiable, Equatable {
    let id: Int
    var title: String
    var done: Bool
}

// Events are DATA, never closures — this is the DSL contract from PLAN.md.
// The emitter renders a constructor call, never a handler body.
enum Event {
    case taskToggled(id: Int)
    case taskSelected(id: Int)
    case draftChanged(text: String)
    case draftSubmitted
    case detailDismissed
}

@Observable
final class Store {
    private(set) var tasks: [Task]
    private(set) var selectedID: Int?
    private(set) var draft: String = ""

    init(rowCount: Int) {
        tasks = (0..<rowCount).map {
            Task(id: $0, title: "Task \($0)", done: $0 % 3 == 0)
        }
    }

    // The single entry point. Mirrors `cljg_dispatch(event)` across the C ABI.
    func dispatch(_ event: Event) {
        switch event {
        case let .taskToggled(id):
            guard let i = tasks.firstIndex(where: { $0.id == id }) else { return }
            tasks[i].done.toggle()
        case let .taskSelected(id):
            selectedID = id
        case let .draftChanged(text):
            draft = text
        case .draftSubmitted:
            guard !draft.isEmpty else { return }
            tasks.append(Task(id: (tasks.last?.id ?? -1) + 1, title: draft, done: false))
            draft = ""
        case .detailDismissed:
            selectedID = nil
        }
    }

    var selected: Task? {
        guard let id = selectedID else { return nil }
        return tasks.first { $0.id == id }
    }
}
