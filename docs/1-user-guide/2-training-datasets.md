# Training datasets

A training dataset is a named list of simulated AOD files that training tasks use as input. The list is fixed once submitted, so the files behind every trained model stay known.

To create a dataset, open **Datasets** and click **Create Training Dataset**. Open a production or one of its runs under **Directories**, or enter the directory in **Search path**. Both ways of choosing files below use that path.

## Selecting files across runs

Click **Random subset** next to **Find AO2Ds** when the dataset should cover several runs. Enter the settings below and click **Select Random Subset**.

![Random subset settings with 6 runs and 1,000 files per run](/docs/static/1-user-guide/2-training-datasets/random-subset.png)

| Setting | Default | Meaning |
|---|---|---|
| Run count | 10 | Number of runs to include |
| Files per run | 5 | Number of files from each run; runs with fewer files are skipped |
| Min file size [MB] | 2048 | Smaller files are ignored; lower this value for productions with small files |

Runs and files are chosen at even intervals, so the same settings always give the same selection. Confirm the replacement if you already selected files. You can add or remove files by hand afterwards.

## Choosing individual files

Click **Find AO2Ds** to search below the chosen path. Each row shows the period, run number, file number and size.

Click a row marked **+** under **Available files** to select it. To remove a file, click its row marked **−** under **Selected files**. On a narrow screen, use the **Available** and **Selected** tabs to switch lists. Selected files are hidden from the available list. Both lists show up to 50 files per page. Use **Previous** and **Next** to browse them. The counts and sizes cover all pages. Your selection is kept when you search another directory, so one dataset can combine several productions.

![New dataset page showing page 2 of available and selected files](/docs/static/1-user-guide/2-training-datasets/files-selected.png)

## Resuming a draft

Reopen the creation-page URL or choose **Resume draft** next to **Create Training Dataset** on the Datasets page. Drafts are labeled with their last edited time in UTC.

![The open Resume draft menu beside Create Training Dataset](/docs/static/1-user-guide/2-training-datasets/resume-draft.png)

A draft expires after the configured inactivity period (one hour by default) or if the app restarts.

## Naming and submitting

Enter a name in **Training dataset name** and click **Submit**. This saves every selected file across all pages. Enter the name again if you left the page before submitting. No two datasets in use can share a name, even across users, so choose a descriptive one such as `LHC24d1-526641`.

Submission takes a moment, because AliceTraINT looks up the production's runs to work out the validity period of models uploaded to CCDB later. The new dataset then appears in the list and can be used in a [training task](/docs/training-tasks).

## Simulated data and O-O / Ne-Ne

Training uses simulated data only. Oxygen-oxygen and neon-neon productions need a different producer configuration; AliceTraINT recognises them from the production's description, so there is no setting for it.

## Viewing and removing datasets

**Datasets** shows 25 datasets per page, newest first by default. Each row shows the dataset name, creator, creation date, and last update.

Filter by dataset name, creator, or creation date. Search by name or username inside **Created by** and choose a creator. **Created from (UTC)** includes the selected day. **Created before (UTC)** ends at the start of the selected day. Choose a sort order and click **Apply**. Filters and sort order stay in the address as you move between pages.

Click a dataset name to see its period and run summaries. Each page shows up to 50 runs. The count and size in a period heading cover the whole period, including runs on other pages.

Click **Remove** to remove one of your own datasets. Training tasks that already use it keep it and show its name followed by "(removed)". It can no longer be chosen for new tasks, and a new dataset can reuse its name.

## Troubleshooting

| Message | Solution |
|---|---|
| `Name must be unique` | Choose another name |
| `… is too high for this path` | Lower the run count, files per run or minimum file size, or open a larger directory |
| `… external service is unreachable` | A CERN service did not respond in time; try again later, or open a smaller directory |
