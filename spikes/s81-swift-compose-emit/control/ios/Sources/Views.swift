import SwiftUI

// Hand-written target output. Every construct here is one the emitter must be
// able to produce. Constraints held deliberately:
//   * zero AnyView
//   * conditionals are literal if/else INSIDE the builder, never a view value
//   * ForEach carries an explicit stable key
//   * handlers are `store.dispatch(<event value>)` — a constructor call, never
//     an inlined body

struct TaskListView: View {
    let store: Store

    var body: some View {
        NavigationStack {
            List {
                Section {
                    ForEach(store.tasks, id: \.id) { task in
                        TaskRow(task: task, store: store)
                    }
                }
                Section {
                    DraftForm(store: store)
                }
            }
            .navigationTitle("Tasks")
        }
    }
}

struct TaskRow: View {
    let task: Task
    let store: Store

    var body: some View {
        HStack {
            // Literal if/else inside the builder. Assigning either branch to a
            // variable would force AnyView and kill diffing.
            if task.done {
                Image(systemName: "checkmark.circle.fill")
                    .foregroundStyle(.green)
            } else {
                Image(systemName: "circle")
                    .foregroundStyle(.secondary)
            }
            Text(task.title)
                .font(.body)
            Spacer()
        }
        .padding(.vertical, 4)
        .contentShape(Rectangle())
        .onTapGesture { store.dispatch(.taskToggled(id: task.id)) }
    }
}

struct DraftForm: View {
    let store: Store

    var body: some View {
        HStack {
            // Two-way binding expressed as one-way dispatch: the DSL question
            // flagged in PLAN.md. Every keystroke crosses the boundary — this
            // is exactly what measurement 7 prices.
            TextField(
                "New task",
                text: Binding(
                    get: { store.draft },
                    set: { store.dispatch(.draftChanged(text: $0)) }
                )
            )
            Button("Add") { store.dispatch(.draftSubmitted) }
                .disabled(store.draft.isEmpty)
        }
    }
}
