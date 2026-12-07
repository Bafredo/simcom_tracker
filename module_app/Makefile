# ============================================================
# Makefile for SIM7670G OpenCPU Application (Qualcomm QCX216)
# ============================================================

CC      ?= arm-none-eabi-gcc
OBJCOPY ?= arm-none-eabi-objcopy
SIZE    ?= arm-none-eabi-size

TARGET  := sim7670_app

INCDIRS := -Iinclude
SRCS    := src/main.c
OBJS    := $(SRCS:.c=.o)

CFLAGS  := -mcpu=cortex-m3 -mthumb -O2 -Wall -fdata-sections -ffunction-sections $(INCDIRS)
LDFLAGS := -mcpu=cortex-m3 -mthumb -Wl,--gc-sections

.PHONY: all clean info

all: $(TARGET).bin

$(TARGET).elf: $(OBJS)
	@echo "Linking $@..."
	@$(CC) $(LDFLAGS) -o $@ $(OBJS)

$(TARGET).bin: $(TARGET).elf
	@$(OBJCOPY) -O binary $< $@

%.o: %.c
	@echo "Compiling $<..."
	@$(CC) $(CFLAGS) -c $< -o $@

clean:
	rm -f $(OBJS) $(TARGET).elf $(TARGET).bin

info:
	@echo "=========================================================="
	@echo "Target: SIM7670G-MNGV OpenCPU (Qualcomm QCX216)"
	@echo "Compiler: $(CC)"
	@echo "Sources: $(SRCS)"
	@echo "=========================================================="

# Host daemon requires verified OpenSSL transport; OpenCPU still needs vendor SDK.
.PHONY: host-agent
host-agent:
	cc -O2 -Wall -Wextra -Werror -DTRACKER_USE_OPENSSL $$(pkg-config --cflags openssl) src/agent.c -o tracker-agent $$(pkg-config --libs openssl)
