#!/usr/bin/env bash

_goplayerctl_completions() {
	local cur="${COMP_WORDS[$COMP_CWORD]}"
	local prev="${COMP_WORDS[$COMP_CWORD - 1]}"
	local root_words="
		play
		pause
		play-pause
		stop
		next
		previous
		position
		volume
		rate
		status
		metadata
		format
		album
		artist
		title
		track
		url
		playing
		playlist
		tracklist
		dump
		dump-json
		tui
		daemon
		mock
		open
		loop
		shuffle
		version
		-h --help
		-p --player=
		-a --all-players
		-i --ignore-player=
		-f --format
		-F --follow
		--copy
		--follow-interval=
		--indent=
		--json
		--tui-scheme=
		--template-help
		-l --list-all
		-v --version"

	case $prev in 
		loop)
			COMPREPLY=($(compgen -W "none track playlist" -- "$cur"))
			return 0
			;;
		shuffle)
			COMPREPLY=($(compgen -W "on off" -- "$cur"))
			return 0
			;;
		-p|--player=|-i|--ignore-player=)
			COMPREPLY=($(compgen -W "$(goplayerctl --list-all)" -- "$cur"))
			return 0
			;;
		--tui-scheme=)
			COMPREPLY=($(compgen -W "arrow vim winamp emacs" -- "$cur"))
			return 0
			;;
		-f|--format)
			COMPREPLY=()
			return 0
			;;
		open)
			compopt -o default
			COMPREPLY=()
			;;
		position|volume|rate|metadata|format)
			COMPREPLY=()
			return 0
			;;
		*)
			COMPREPLY=($(compgen -W "$root_words" -- "$cur"))
			return 0
			;;
	esac
}

complete -F _goplayerctl_completions goplayerctl
