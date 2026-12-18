UI_DIR   = ui

.PHONY: all clean deps build-ui site watch

all: deps build-ui

deps:
	cd $(UI_DIR) && npm ci --ignore-scripts

build-ui:
	cd $(UI_DIR) && npm run build
	cd $(UI_DIR) && npm run build:lite

site:
ifndef SPEC
	$(error SPEC is required: make site SPEC=/path/to/openapi.yaml OUT=/tmp/output TITLE="My API")
endif
ifndef OUT
	$(error OUT is required: make site SPEC=/path/to/openapi.yaml OUT=/tmp/output TITLE="My API")
endif
ifndef TITLE
	$(error TITLE is required: make site SPEC=/path/to/openapi.yaml OUT=/tmp/output TITLE="My API")
endif
	cd .. && rm -rf $(OUT) && go run ./printingpress/cmd/press/main.go \
		-spec $(SPEC) $(if $(BASEPATH),-base-path $(BASEPATH)) -out $(OUT) -title "$(TITLE)"

watch:
ifndef SPEC
	$(error SPEC is required: make watch SPEC=/path/to/openapi.yaml OUT=/tmp/output TITLE="My API")
endif
ifndef OUT
	$(error OUT is required: make watch SPEC=/path/to/openapi.yaml OUT=/tmp/output TITLE="My API")
endif
ifndef TITLE
	$(error TITLE is required: make watch SPEC=/path/to/openapi.yaml OUT=/tmp/output TITLE="My API")
endif
	$(eval PP_DIR := $(shell pwd))
	@echo "Watching $(UI_DIR)/src for changes..."
	@fswatch -o $(UI_DIR)/src | while read; do \
		echo "--- change detected, rebuilding ---"; \
		(cd $(PP_DIR)/$(UI_DIR) && npm run build --silent 2>&1) \
		&& (cd $(PP_DIR)/.. && go run ./printingpress/cmd/press/main.go \
			-spec $(SPEC) $(if $(BASEPATH),-base-path $(BASEPATH)) -out $(OUT) -title "$(TITLE)" 2>&1) \
		&& echo "--- done ---" \
		|| echo "--- build failed ---"; \
	done

clean:
	rm -rf $(UI_DIR)/node_modules $(UI_DIR)/dist
