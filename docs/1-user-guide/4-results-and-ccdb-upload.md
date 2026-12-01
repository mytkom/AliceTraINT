# Results and CCDB upload

A training task's page collects everything the training module sent back: plots, ONNX models and logs. From there, a completed task's models can be uploaded to CCDB, where O2Physics analyses read them.

Open **Tasks** and click a task's name. Results appear step by step while the task runs: the logs of each step when it ends, the ONNX files after training and the plots at the end. A failed task shows only its logs.

## Plots

The **Results atlas** shows up to six plots per page. Enter part of a plot name or choose a category, then click **Apply**. Search ignores case. Use **Previous** and **Next** to page through the matches. A plot uses the category provided by the training machine. Plots uploaded without a category appear under **All categories** and can be found by name.

Click a thumbnail to load the full-size plot. **Previous plot**, **Next plot** and the arrow keys move within the current page. **Open original** opens the file in a new tab. Close the viewer with **Close** or Escape.

![Results atlas with plot thumbnails, category filter and log sidebar](/docs/static/1-user-guide/4-results-and-ccdb-upload/gallery.png)

For each particle, the gallery has:

- the model's performance against momentum: purity, efficiency and F1 score, and a precision-recall curve;
- the importance of each input variable, for each combination of detectors (for example `TPC_TOF.png`);
- the distributions of the input variables, as histograms, box plots, density plots and 2D plots;
- the share of each particle species and of tracks with missing detectors.

Some uploads use the same file names for different particles, so the title inside a plot, such as "Purity vs p (proton)", says which particle it belongs to.

## ONNX files

**ONNX files** lists one model per particle, six in total. Click **Download** to save a model.

| File | Particle | Name in CCDB |
|---|---|---|
| `pion.onnx` | π⁺ | `simple_model_211` |
| `antipion.onnx` | π⁻ | `simple_model_0211` |
| `kaon.onnx` | K⁺ | `simple_model_321` |
| `antikaon.onnx` | K⁻ | `simple_model_0321` |
| `proton.onnx` | p | `simple_model_2212` |
| `antiproton.onnx` | p̄ | `simple_model_02212` |

The number in the CCDB name is the particle's PDG code, with a leading `0` for the antiparticle.

## Logs

**Log files** sits beside the plots on desktop, below **ONNX files**, and above the plots on narrow screens. It groups the logs by the task's status when the training module uploaded them, **Training** or **Benchmarking**, with the time of the last upload in each group. Each step of the training module uploads two logs, standard output and standard error. Click **Show** to open a log in the browser or **Download** to save it.

| Log | Step |
|---|---|
| `dataset_out.log`, `dataset_err.log` | Preparing the dataset: downloading the AOD files, running the PIDML producer and subsampling |
| `pdi_train_out.log`, `pdi_train_err.log` | Training the models |
| `pdi_plots_out.log`, `pdi_plots_err.log` | Creating the plots |

When a task fails, the last log uploaded belongs to the step that failed. Its error log usually explains why.

A restarted task keeps the logs of its earlier runs. The latest run is shown first, and each earlier run is collapsed under **Earlier run** with its start time.

## Uploading to CCDB

**Upload to CCDB** appears at the top of **ONNX files** once the task is Completed ([Task statuses](/docs/training-tasks#sec-task-statuses)). Click it and confirm, and AliceTraINT uploads all six models to CCDB under the path the operator configured (see [Configuration](/docs/configuration#sec-ccdb)). The task's status then changes to Uploaded.

On an uploaded task the button reads **Reupload to CCDB** and uploads the six models again, with the same validity period.

> **An upload cannot be undone from AliceTraINT.** The models stay in CCDB, and analyses that read this path can pick them up for runs in their validity period. Any logged-in user can upload any completed task, so check the plots before you upload.

## Validity period

Each model is valid in CCDB from the start of the first run to the end of the last run of the dataset's productions. AliceTraINT works out this range when the dataset is created.

## Troubleshooting

| Message | Solution |
|---|---|
| `TrainingTask's result file: … not found` | The task does not have all six models, so nothing was uploaded. Check the training logs and run the task again |
| `… external service is unreachable` | CCDB or MonALISA did not respond; try again later |
