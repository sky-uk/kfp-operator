PROTOPATH := $(HOME)/.proto

define get-proto
	mkdir -p $(PROTOPATH) && \
	cd $(PROTOPATH); \
	[ -d "$(1)@$(2)" ] || { \
		git clone --no-checkout --branch $(2) --single-branch https://$(1) $(1)@$(2) && \
		cd $(1)@$(2) && \
		git sparse-checkout set --no-cone *.proto && \
		git checkout tags/$(2) -b master; \
	}
endef
