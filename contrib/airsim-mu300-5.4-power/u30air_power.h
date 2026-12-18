// SPDX-License-Identifier: GPL-2.0-only
/* Included only by the pinned U30 Air SQC charger. All slow paths hold
 * power_lock. The USB PHY notifier only invalidates the attachment. */
#define U30_PD_NAME "sprd-tcpm-source-psy-sc27xx-pd"
#define U30_PDO SPRD_PDO_FIXED(5000, 3000, 0)
#define U30_IIN ((3000 - BQ2560X_REG00_IINLIM_BASE) / BQ2560X_REG00_IINLIM_LSB)
#define U30_BOOT_IIN ((1000 - BQ2560X_REG00_IINLIM_BASE) / BQ2560X_REG00_IINLIM_LSB)
#define U30_USB_IIN ((500 - BQ2560X_REG00_IINLIM_BASE) / BQ2560X_REG00_IINLIM_LSB)
#define U30_BOOT_FCC (2040 / BQ2560X_REG02_ICHG_LSB)
#define U30_FCC (3000 / BQ2560X_REG02_ICHG_LSB)

static bool u30_fixed(u32 pdo, int ma)
{
	return sprd_pdo_type(pdo) == SPRD_PDO_TYPE_FIXED &&
		sprd_pdo_fixed_voltage(pdo) == 5000 &&
		sprd_pdo_max_current(pdo) >= ma;
}

static bool u30_battery_ok(struct bq2560x_charger_info *info)
{
	struct power_supply *fg;
	union power_supply_propval v = { 0 };
	bool ok;

	if (!info->init_finished || info->suspended || info->otg_enable ||
	    info->hw_mode != BQ25601_MASTER || !READ_ONCE(info->limit) ||
	    info->client->addr != 0x6b || !info->u30_board ||
	    (strcmp(info->name, "bq25601") && strcmp(info->name, "sgm41511") &&
	     strcmp(info->name, "upm6910h")))
		return false;

	fg = power_supply_get_by_name(BQ2560X_BATTERY_NAME);
	if (!fg)
		return false;
	/* On this specific FGU CONSTANT_CHARGE_VOLTAGE is measured VBUS. */
	ok = !power_supply_get_property(fg, POWER_SUPPLY_PROP_PRESENT, &v) &&
		v.intval == 1 &&
		!power_supply_get_property(fg, POWER_SUPPLY_PROP_HEALTH, &v) &&
		v.intval == POWER_SUPPLY_HEALTH_GOOD &&
		!power_supply_get_property(fg, POWER_SUPPLY_PROP_TEMP, &v) &&
		v.intval >= 150 && v.intval < 400 &&
		!power_supply_get_property(fg, POWER_SUPPLY_PROP_VOLTAGE_NOW, &v) &&
		v.intval >= 3300000 && v.intval < 4250000 &&
		!power_supply_get_property(fg, POWER_SUPPLY_PROP_CONSTANT_CHARGE_VOLTAGE, &v) &&
		v.intval >= 4750000 && v.intval <= 5250000;
	power_supply_put(fg);
	return ok;
}

static int u30_checked_write(struct bq2560x_charger_info *info,
			     u8 reg, u8 mask, u8 value)
{
	u8 actual;

	if (bq2560x_update_bits(info, reg, mask, value) ||
	    bq2560x_read(info, reg, &actual) || (actual & mask) != value)
		return -EIO;
	return 0;
}

/* Only raise untouched vendor boot settings after an explicit contract.
 * Once SQC votes a lower limit we never reinterpret it as a boot default. */
static int u30_charge(struct bq2560x_charger_info *info, bool check_only)
{
	u8 input, control, fcc, status, fault, dpm;

	if (bq2560x_read(info, BQ2560X_REG_00, &input) ||
	    bq2560x_read(info, BQ2560X_REG_01, &control) ||
	    bq2560x_read(info, BQ2560X_REG_02, &fcc) ||
	    bq2560x_read(info, BQ2560X_REG_08, &status) ||
	    bq2560x_read(info, BQ2560X_REG_09, &fault) ||
	    bq2560x_read(info, BQ2560X_REG_0A, &dpm))
		return -EIO;
	if ((input & BQ2560X_REG00_ENHIZ_MASK) ||
	    (control & BQ2560X_REG01_OTG_CONFIG_MASK) ||
	    !(control & BQ2560X_REG01_CHG_CONFIG_MASK) ||
	    !(status & BQ2560X_REG08_PG_STAT_MASK) ||
	    (status & BQ2560X_REG08_THERM_STAT_MASK) || fault ||
	    (status & BQ2560X_REG08_CHRG_STAT_MASK) !=
	    (BQ2560X_REG08_CHRG_STAT_FASTCHG << BQ2560X_REG08_CHRG_STAT_SHIFT) ||
	    !(dpm & BQ2560X_REG0A_VBUS_GD_MASK) ||
	    (dpm & (BQ2560X_REG0A_VINDPM_STAT_MASK | BQ2560X_REG0A_ACOV_STAT_MASK)))
		return -EPERM;

	/* The vendor probe identifies UPM by PN, sub-ID and register A7.
	 * Accept only the observed USB profile with an existing fixed PD
	 * contract. Never negotiate up from a weak supply on this chip. */
	if (!strcmp(info->name, "upm6910h")) {
		u8 id;

		if (check_only || info->u30_input_voted || info->u30_fcc_voted ||
		    bq2560x_read(info, BQ2560X_REG_0B, &id) || id != 0x14 ||
		    status != 0x34 || control != 0x9a ||
		    (!info->u30_active && (input != U30_USB_IIN || fcc != 0xa2)))
			return -EPERM;
	} else if ((input & BQ2560X_REG00_IINLIM_MASK) < U30_IIN &&
		   ((input & BQ2560X_REG00_IINLIM_MASK) != U30_BOOT_IIN ||
		    info->u30_input_voted)) {
		return -EPERM;
	}
	input &= BQ2560X_REG00_IINLIM_MASK;
	fcc &= BQ2560X_REG02_ICHG_MASK;
	if (info->u30_active)
		return input == U30_IIN && fcc == U30_FCC ? 0 : -ECANCELED;
	if ((fcc != U30_BOOT_FCC && fcc != U30_FCC) ||
	    (info->u30_fcc_voted && fcc != U30_FCC))
		return -EPERM;
	if (check_only)
		return input == U30_BOOT_IIN ? 0 : -EPERM;
	/* Clamp a factory 3.2 A ceiling. Never put 3.2 A back on a 3 A port. */
	if (atomic_read(&info->u30_lost))
		return -ENOLINK;
	info->u30_input_restore = input < U30_IIN ? input : 0;
	if (input != U30_IIN && u30_checked_write(info, BQ2560X_REG_00,
						 BQ2560X_REG00_IINLIM_MASK, U30_IIN))
		return -EIO;
	if (fcc != U30_FCC) {
		if (atomic_read(&info->u30_lost))
			return -ENOLINK;
		info->u30_restore = true; /* Includes failed write/readback. */
		if (u30_checked_write(info, BQ2560X_REG_02,
				      BQ2560X_REG02_ICHG_MASK, U30_FCC))
			return -EIO;
	}
	info->u30_active = true;
	return 0;
}

static bool u30_sink(struct sprd_tcpm_port *p)
{
	return p->attached && p->vbus_present && p->vbus_charge &&
		!p->vbus_source && p->pwr_role == TYPEC_SINK &&
		!p->power_role_swap && !p->pps_data.active && p->pd_capable &&
		p->explicit_contract && p->supply_voltage == 5000 &&
		p->nr_source_caps && u30_fixed(p->source_caps[0], 3000) &&
		p->nr_snk_default_pdo && u30_fixed(p->snk_default_pdo[0], 3000);
}

/* Source_Capabilities alone cannot authorize a current change. Only
 * PS_RDY updates current_limit. One request at most per manual start. */
static int u30_step(struct bq2560x_charger_info *info)
{
	struct power_supply *psy;
	struct sprd_tcpm_port *p;
	u32 pdo = U30_PDO;
	bool request = false;
	int ret = -ENOLINK;

	if (atomic_read(&info->u30_lost) || !u30_battery_ok(info))
		return -EPERM;
	psy = power_supply_get_by_name(U30_PD_NAME);
	if (!psy)
		return -ENODEV;
	p = power_supply_get_drvdata(psy);
	if (!p || p->psy != psy)
		goto put;

	mutex_lock(&p->lock);
	if (!u30_sink(p) || atomic_read(&info->u30_lost) ||
	    (!strcmp(info->name, "upm6910h") && p->usb_type != POWER_SUPPLY_USB_TYPE_PD))
		goto unlock;
	if (!info->u30_active && info->u30_pd &&
	    !time_before(jiffies, info->u30_deadline))
		goto unlock;
	if (p->state == SNK_READY && p->current_limit == 3000 &&
	    p->nr_snk_pdo && u30_fixed(p->snk_pdo[0], 3000)) {
		ret = u30_charge(info, false);
	} else if (!info->u30_active && !info->u30_pd &&
		   p->state == SNK_READY && p->current_limit == 2000 &&
		   p->nr_snk_pdo == 1 &&
		   p->snk_pdo[0] == SPRD_PDO_FIXED(5000, 2000, 0) &&
		   p->operating_snk_mw == 10000) {
		/* Only upgrade the driver's fixed 2 A fallback. */
		if (!u30_charge(info, true))
			request = true;
	} else if (!info->u30_active && info->u30_pd) {
		ret = 0;
	}
unlock:
	mutex_unlock(&p->lock);
	if (request && !atomic_read(&info->u30_lost)) {
		ret = sprd_tcpm_update_sink_capabilities(p, &pdo, 1, 15000);
		if (!ret) {
			info->u30_pd = true;
			info->u30_deadline = jiffies + msecs_to_jiffies(3000);
		}
	}
put:
	power_supply_put(psy);
	return atomic_read(&info->u30_lost) ? -ENOLINK : ret;
}

static int u30_stop_locked(struct bq2560x_charger_info *info)
{
	struct power_supply *psy;
	struct sprd_tcpm_port *p;
	u32 fallback = SPRD_PDO_FIXED(5000, 2000, 0);
	bool ours = false;
	u8 fcc;
	int ret = 0;

	info->u30_active = false;
	if (info->u30_restore) {
		if (bq2560x_read(info, BQ2560X_REG_02, &fcc) ||
		    ((fcc & BQ2560X_REG02_ICHG_MASK) == U30_FCC &&
		     u30_checked_write(info, BQ2560X_REG_02,
				       BQ2560X_REG02_ICHG_MASK, U30_BOOT_FCC)))
			ret = -EIO;
		else
			info->u30_restore = false;
	}
	/* Attempt both reductions even if one I2C transaction failed. */
	if (info->u30_input_restore) {
		u8 input;

		if (bq2560x_read(info, BQ2560X_REG_00, &input) ||
		    ((input & BQ2560X_REG00_IINLIM_MASK) == U30_IIN &&
		     u30_checked_write(info, BQ2560X_REG_00,
				       BQ2560X_REG00_IINLIM_MASK, info->u30_input_restore)))
			ret = -EIO;
		else
			info->u30_input_restore = 0;
	}
	if (ret || !info->u30_pd)
		return ret;
	/* TCPM restores its own default PDOs on detach. Never restore an
	 * old request on a replacement cable or over a new native policy. */
	if (!atomic_read(&info->u30_lost)) {
		psy = power_supply_get_by_name(U30_PD_NAME);
		if (!psy)
			return -ENODEV;
		p = power_supply_get_drvdata(psy);
		if (p && p->psy == psy) {
			mutex_lock(&p->lock);
			ours = p->attached && p->pwr_role == TYPEC_SINK &&
				!p->pps_data.active && p->nr_snk_pdo == 1 &&
				p->snk_pdo[0] == U30_PDO && p->operating_snk_mw == 15000;
			mutex_unlock(&p->lock);
			if (ours && !atomic_read(&info->u30_lost))
				ret = sprd_tcpm_update_sink_capabilities(p, &fallback, 1, 10000);
		}
		power_supply_put(psy);
	}
	if (!ret)
		info->u30_pd = false;
	return ret;
}

static void u30_yield(struct bq2560x_charger_info *info)
{
	if (info->u30_active || info->u30_pd) {
		info->u30_restore_failed = true;
		mod_delayed_work(system_wq, &info->u30_work, 0);
	}
}

static void u30_quiesce(struct bq2560x_charger_info *info)
{
	mutex_lock(&info->power_lock);
	info->init_finished = 0;
	if (u30_stop_locked(info))
		dev_err(info->dev, "3A rollback failed\n");
	mutex_unlock(&info->power_lock);
	cancel_delayed_work_sync(&info->u30_work);
}

static void u30_monitor(struct work_struct *work)
{
	struct bq2560x_charger_info *info =
		container_of(to_delayed_work(work), struct bq2560x_charger_info, u30_work);

	mutex_lock(&info->power_lock);
	if (!info->init_finished) {
		mutex_unlock(&info->power_lock);
		return;
	}
	if ((info->u30_active || info->u30_pd) && !info->u30_restore_failed &&
	    u30_step(info))
		info->u30_restore_failed = true;
	if (info->u30_restore_failed)
		info->u30_restore_failed = !!u30_stop_locked(info);
	if (info->u30_active || info->u30_pd || info->u30_restore ||
	    info->u30_input_restore)
		schedule_delayed_work(&info->u30_work, msecs_to_jiffies(250));
	mutex_unlock(&info->power_lock);
}

static ssize_t u30_show(struct device *dev, struct device_attribute *attr, char *buf)
{
	struct bq2560x_charger_info *info = dev_get_drvdata(dev);
	const char *state;

	mutex_lock(&info->power_lock);
	state = info->u30_restore_failed ? "rollback_pending" :
		info->u30_active ? "active" : info->u30_pd ? "negotiating" : "off";
	mutex_unlock(&info->power_lock);
	return scnprintf(buf, PAGE_SIZE, "%s\n", state);
}

static ssize_t u30_store(struct device *dev, struct device_attribute *attr,
			 const char *buf, size_t count)
{
	struct bq2560x_charger_info *info = dev_get_drvdata(dev);
	int ret = 0;

	mutex_lock(&info->power_lock);
	if (sysfs_streq(buf, "0")) {
		ret = u30_stop_locked(info);
		info->u30_restore_failed = !!ret;
	} else if (!sysfs_streq(buf, "1")) {
		ret = -EINVAL;
	} else if (info->u30_active || info->u30_pd || info->u30_restore ||
		   info->u30_input_restore) {
		ret = -EBUSY;
	} else {
		atomic_set(&info->u30_lost, 0);
		ret = u30_step(info);
		if (ret)
			info->u30_restore_failed = !!u30_stop_locked(info);
		if (!ret || info->u30_restore_failed)
			schedule_delayed_work(&info->u30_work, msecs_to_jiffies(250));
	}
	mutex_unlock(&info->power_lock);
	return ret ? ret : (ssize_t)count;
}
static DEVICE_ATTR(u30air_3a, 0600, u30_show, u30_store);
