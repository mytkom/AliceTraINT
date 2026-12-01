# Training tasks

A training task trains one configuration on one training dataset. It waits in a queue until a training machine takes it, and the machine sends back logs, ONNX models and plots.

## Browsing training tasks

Open **Tasks** in the navigation. On narrow screens, open the menu first.
Select a task name to view its details. The **Status** column shows the current
state. On narrow screens, scroll the table horizontally to see all columns.

Tasks are shown 25 at a time, newest first. Use **Previous** and **Next** below
the table to move between pages. You can filter by task name, creator, training
dataset, status, and creation dates in UTC. The list shows times in UTC too. **Created from** includes the chosen
day. **Created before** excludes the chosen day and everything after it. Type
dates as DD/MM/YYYY or use the calendar.
Open **Created by** or **Training dataset** to search and select an option. Creator search matches
names and usernames. Task name searches match part of the name. Choose a sort
order and click **Apply** to start at the first page. **Clear** restores the
default list.

The address records your filters, sort order and page. You can reload the view,
bookmark it, or return to it with the browser’s Back and Forward buttons.

The theme follows your device until you use the **Dark mode** button. The app
remembers your choice in the current browser.

## Creating a task

Open **Tasks** and click **Create Training Task**. Enter a **Task name**, search for and select a **Training dataset** and adjust the configuration below, then click **Submit**. The new task is Queued.

![Task form with the name, the dataset, the Events group with Use subsample ticked, and the Data group](/docs/static/1-user-guide/3-training-tasks/task-form.png)

Task names are unique within a dataset, so the same name can be used again on another dataset. You can choose from active datasets.

## Configuration

Select a group heading to expand or collapse its settings. Data starts open, and you can keep several groups open at once. Collapsing a group keeps its current values. If a field in a collapsed group needs a correction, submitting the form opens that group and takes you to the field.

Every setting has a short description on the form, and the defaults are a reasonable start.

| Group | What it sets |
|---|---|
| Events | Whether the dataset is subsampled to a fixed number of events after the producer, and that number |
| Data | How the data is split into training and test sets, which input columns are used and how outliers are filtered |
| Model | The architecture and its settings |
| Training | Optimizer, learning-rate schedule, batch size, number of epochs, early stopping and class balancing |
| Validation | How often the model is validated during training |
| General | The random seed |

Expand **Events** and tick **Use subsample**, then keep the default **Count** of 400000 or enter another value. The training module currently needs a count, and a task without one fails as soon as a training machine takes it.

**Architecture** in the Model group selects one of seven models. The form then shows only the settings of that model.

Only Attention, the default, is currently supported. The other architectures are on the form but have not been verified with the current training module, so a task that uses one of them may fail or give wrong results.

| Architecture | Kind | Support | Description |
|---|---|---|---|
| Attention | Neural network | Supported | Embeds the inputs, then combines them with multi-head attention blocks and attention pooling |
| MLP | Neural network | Not verified | Fully connected layers; missing detector values are filled in as set by **Missing data strategy** |
| Ensemble | Neural network | Not verified | Fully connected layers, with the same settings as MLP except the missing-data strategy |
| Attention DANN | Neural network | Not verified | The attention network with a domain classifier trained adversarially (DANN) |
| Attention CDAN | Neural network | Not verified | The attention network with a conditional domain-adversarial classifier (CDAN) |
| Boosting LightGBM | Gradient boosting | Not verified | LightGBM trees; their hyperparameters are searched with Optuna in the given ranges |
| Boosting XGBoost | Gradient boosting | Not verified | XGBoost trees; their hyperparameters are searched with Optuna in the given ranges |

## Reusing a configuration

On a task’s page, **Task details** below the plots links to the training dataset and its file summary. Removed datasets retain their name.

Under **Configuration**, **Reuse in new task** opens the form with that task's dataset and configuration filled in, and its name followed by "(copy)". **Copy JSON** copies the configuration to the clipboard.

To run one of your own failed tasks again, click **Restart task** next to its status and confirm. The task returns to Queued with the same name, dataset and configuration. Its plots and ONNX files are removed, and its logs stay. To change the configuration first, use **Reuse in new task** instead. Tasks cannot be edited or removed.

## How tasks are assigned

All tasks wait in one shared queue. A training machine that asks for work gets the oldest Queued task, whoever created it, so any registered machine may train your task. Each machine asks again every few seconds while it is idle and takes one task at a time.

## Task statuses

| Status | Meaning |
|---|---|
| Queued | Waiting for a training machine |
| Training | A machine has taken the task. It downloads and prepares the dataset, then trains the models |
| Benchmarking | The models are trained and their ONNX files uploaded; the machine creates the plots |
| Completed | All results are in, and the models can be uploaded to CCDB |
| Uploaded | The models were uploaded to CCDB |
| Failed | A step failed on the training machine |

A task moves forward through these statuses, and only the training machine or a CCDB upload changes them, except that **Restart task** returns a Failed task to Queued. Reuploading an Uploaded task keeps it Uploaded.

```mermaid
stateDiagram-v2
  accTitle: Task status lifecycle
  accDescr: A new task is Queued. A training machine takes it and it becomes Training, which covers preparing the dataset and training. It becomes Benchmarking while plots are made, then Completed. Uploading to CCDB makes it Uploaded. Training or Benchmarking can end in Failed, and the task's owner can restart a Failed task, which returns it to Queued.

  [*] --> Queued: task created
  Queued --> Training: machine takes the task
  Training --> Benchmarking: models trained
  Benchmarking --> Completed: plots created
  Completed --> Uploaded: upload to CCDB
  Training --> Failed
  Benchmarking --> Failed
  Failed --> Queued: owner restarts the task
```

## Troubleshooting

| Problem | Solution |
|---|---|
| The task is Failed | Open the task and read its logs, starting with the error log of the last step ([Logs](/docs/results-and-ccdb-upload#sec-logs)). Restart it once the cause is fixed |
| The task stays Queued or Training for a long time | Check on **Machines** that a training machine is active, and ask its owner |
