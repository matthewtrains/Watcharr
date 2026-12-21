<script lang="ts">
	import { onMount } from "svelte";
	import { goto } from "$app/navigation";
	import { resolve } from "$app/paths";
	import Spinner from "@/lib/Spinner.svelte";
	import { req } from "@/lib/util/api";
	import { clearActiveFilters, store } from "@/store.svelte";

	interface Stat {
		label: string;
		count: number;
	}

	interface TopRated {
		title: string;
		rating: number;
		year: string;
	}

	interface LibraryStats {
		total: number;
		byType: Stat[];
		byStatus: Stat[];
		byYear: Stat[];
		byGenre: Stat[];
		ratingDist: Stat[];
		addedByMonth: Stat[];
		topRated: TopRated[];
		avgRating: number;
		ratedCount: number;
		finishedMovieMinutes: number;
		genresMissing: number;
	}

	let stats = $state<LibraryStats>();
	let loading = $state(true);
	let failed = $state(false);

	const finished = $derived(
		stats?.byStatus.find((s) => s.label === "FINISHED")?.count ?? 0,
	);
	const movieHours = $derived(
		Math.round((stats?.finishedMovieMinutes ?? 0) / 60),
	);
	const yearsNewestFirst = $derived([...(stats?.byYear ?? [])].reverse());
	const recentMonths = $derived((stats?.addedByMonth ?? []).slice(-12));

	async function load() {
		loading = true;
		failed = false;
		try {
			stats = await req.get<LibraryStats>("/library/stats");
		} catch (err) {
			console.error("stats: Failed to load!", err);
			failed = true;
		} finally {
			loading = false;
		}
	}

	onMount(load);

	function typeLabel(l: string) {
		switch (l) {
			case "movie":
				return "Movies";
			case "tv":
				return "Shows";
			case "game":
				return "Games";
			case "book":
				return "Books";
		}
		return l;
	}

	function statusLabel(l: string) {
		return l.charAt(0) + l.slice(1).toLowerCase();
	}

	/** Jump to your list with just this year/genre filter applied. */
	function filterBy(kind: "year" | "genre", label: string) {
		clearActiveFilters();
		store.activeFilters[kind] = [label];
		// HACK so the setter can save change to localStorage.
		store.activeFilters = store.activeFilters;
		goto(resolve("/"));
	}
</script>

<svelte:head>
	<title>Stats</title>
</svelte:head>

{#snippet bars(
	items: Stat[],
	kind?: "year" | "genre",
	fmt?: (l: string) => string,
)}
	{@const max = Math.max(1, ...items.map((i) => i.count))}
	<div class="bars">
		{#each items as it (it.label)}
			<button
				class="plain row"
				disabled={!kind}
				onclick={() => kind && filterBy(kind, it.label)}
			>
				<span class="lbl">{fmt ? fmt(it.label) : it.label}</span>
				<span class="track">
					<span class="fill" style:width={`${(it.count / max) * 100}%`}></span>
				</span>
				<span class="cnt">{it.count}</span>
			</button>
		{/each}
	</div>
{/snippet}

<div class="stats">
	<h2 class="norm">Your Stats</h2>

	{#if loading}
		<Spinner />
	{:else if failed || !stats}
		<p>Failed to load your stats.</p>
		<button onclick={load}>Retry</button>
	{:else if stats.total === 0}
		<p>Nothing here yet. Add something to your list first.</p>
	{:else}
		<div class="cards">
			<div class="card">
				<span class="num">{stats.total}</span>
				<span class="desc">In your list</span>
			</div>
			<div class="card">
				<span class="num">{finished}</span>
				<span class="desc">Finished</span>
			</div>
			<div class="card">
				<span class="num">
					{stats.ratedCount > 0 ? stats.avgRating.toFixed(1) : "-"}
				</span>
				<span class="desc">Avg rating ({stats.ratedCount} rated)</span>
			</div>
			<div class="card">
				<span class="num">{movieHours}h</span>
				<span class="desc">Movies finished</span>
			</div>
		</div>

		<div class="grid">
			<section>
				<h3 class="norm sm-caps">By type</h3>
				{@render bars(stats.byType, undefined, typeLabel)}
			</section>
			<section>
				<h3 class="norm sm-caps">By status</h3>
				{@render bars(stats.byStatus, undefined, statusLabel)}
			</section>
			<section>
				<h3 class="norm sm-caps">Ratings</h3>
				{@render bars(stats.ratingDist)}
			</section>
			<section>
				<h3 class="norm sm-caps">Added per month</h3>
				{@render bars(recentMonths)}
			</section>
			<section>
				<h3 class="norm sm-caps">Genres</h3>
				{#if stats.byGenre.length > 0}
					<div class="scroll">
						{@render bars(stats.byGenre, "genre")}
					</div>
				{/if}
				{#if stats.genresMissing > 0}
					<p class="note">
						Genres are still loading for {stats.genresMissing} titles. A few are fetched
						every hour, or open a title to load it right away.
					</p>
				{/if}
			</section>
			<section>
				<h3 class="norm sm-caps">Release years</h3>
				<div class="scroll">
					{@render bars(yearsNewestFirst, "year")}
				</div>
			</section>
		</div>

		{#if stats.topRated.length > 0}
			<section>
				<h3 class="norm sm-caps">Top rated</h3>
				<ol class="top">
					{#each stats.topRated as t, i (`${i}-${t.title}`)}
						<li>
							<span class="t">
								{t.title}
								{#if t.year}<span class="y">{t.year}</span>{/if}
							</span>
							<span class="r">{t.rating}</span>
						</li>
					{/each}
				</ol>
			</section>
		{/if}
	{/if}
</div>

<style lang="scss">
	.stats {
		width: 100%;
		max-width: 900px;
		margin: 0 auto;
		padding: 20px 20px 90px 20px;
		display: flex;
		flex-flow: column;
		gap: 20px;
	}

	.cards {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
		gap: 10px;

		.card {
			display: flex;
			flex-flow: column;
			align-items: center;
			padding: 14px 10px;
			border: 2px solid currentColor;
			border-radius: 12px;

			.num {
				font-size: 30px;
				font-weight: bold;
			}

			.desc {
				font-size: 13px;
				opacity: 0.7;
				text-align: center;
			}
		}
	}

	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(300px, 1fr));
		gap: 24px 30px;
	}

	section h3 {
		margin-bottom: 8px;
	}

	.scroll {
		max-height: 360px;
		overflow-y: auto;
	}

	.bars {
		display: flex;
		flex-flow: column;
		gap: 2px;

		.row {
			display: flex;
			flex-flow: row;
			align-items: center;
			gap: 8px;
			width: 100%;
			padding: 4px 6px;
			text-align: left;

			&:disabled {
				cursor: default;
			}

			.lbl {
				flex: 0 0 90px;
				overflow: hidden;
				text-overflow: ellipsis;
				white-space: nowrap;
			}

			.track {
				flex: 1 1 auto;
				height: 10px;
				border-radius: 5px;
				background-color: rgba(128, 128, 128, 0.25);
				overflow: hidden;

				.fill {
					display: block;
					height: 100%;
					border-radius: 5px;
					background-color: #f5c518;
				}
			}

			.cnt {
				flex: 0 0 34px;
				text-align: right;
				font-variant-numeric: tabular-nums;
			}
		}
	}

	.note {
		font-size: 13px;
		opacity: 0.7;
		margin-top: 8px;
	}

	.top {
		list-style-position: inside;
		display: flex;
		flex-flow: column;
		gap: 6px;
		padding: 0;

		li {
			display: flex;
			justify-content: space-between;
			gap: 10px;

			.y {
				opacity: 0.6;
				margin-left: 6px;
			}

			.r {
				font-weight: bold;
				color: #f5c518;
			}
		}
	}
</style>
